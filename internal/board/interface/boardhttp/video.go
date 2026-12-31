//declscope:core

package boardhttp

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardview"
	"github.com/sogengineer/improvement-loop-skills/internal/board/application/pullflow"
	"github.com/sogengineer/improvement-loop-skills/internal/board/domain/pulls"
	"github.com/sogengineer/improvement-loop-skills/internal/board/domain/videomake"
	"github.com/sogengineer/improvement-loop-skills/internal/board/infrastructure/makework"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

// WHY: POST /pull は Approve と draft の形が決まっているので、広げずに別の口にする
const (
	videoPath       = "/video"
	videoStatusPath = "/video.json"
	videoFilePath   = "/video.mp4"

	videoRuns     = 8
	videoQueued   = 64
	videoCanceled = "canceled"

	videoChoose     = "choose"
	videoChooseMade = "choose-made"
	videoCancel     = "cancel"
)

// WHY: ファイルの場所の欄を持たせない。受けると手元のどのファイルも上げられる
type videoAsked struct {
	Lane   string `json:"lane"`
	Act    string `json:"act"`
	Number int    `json:"number"`
	Pick   string `json:"pick"`
	Seen   string `json:"seen"`
	ID     string `json:"id"`
}

type videoTarget struct {
	repo   string
	number int
}

type videoState struct {
	Number int `json:"number"`
	pullflow.VideoJob
}

type videoStates struct {
	Schema int          `json:"schema"`
	Jobs   []videoState `json:"jobs"`
}

func (s *Server) video(loop boardview.LoopSource, body []byte, language message.Language) (int, any) {
	var asked videoAsked
	if !decode(body, &asked) {
		return http.StatusBadRequest, said(refused)
	}
	// WHY: 選んだ後に打ち切られても、写しは消せるようにする
	if asked.Act == videoCancel {
		s.Video.Cancel(asked.Pick)
		return http.StatusOK, said(recorded)
	}
	target, code := s.videoTargetOf(loop, asked.Lane, asked.Number)
	if code != 0 {
		return code, said(refused)
	}
	switch asked.Act {
	case videoChoose:
		return s.chooseVideo(target)
	case videoChooseMade:
		if s.Studio == nil {
			break
		}
		return s.chooseMade(target, asked.ID)
	case string(pullflow.VideoAttach):
		// WHY: 選びと違う PR の番号を通すと、画面に出した PR と別の PR に付く
		if !s.pickedFor(asked.Pick, target) {
			return videoRefused(pulls.VideoNoPick)
		}
		return s.startVideo(s.Video.Attach(asked.Pick, language))
	case string(pullflow.VideoRemove):
		return s.startVideo(s.Video.Remove(target.repo, target.number, asked.Seen))
	}
	return http.StatusBadRequest, said(refused)
}

// WHY: 打ち切りや別の要求の PR の番号を通すと、画面に出ない PR の本文を書き換えられる
func (s *Server) videoTargetOf(loop boardview.LoopSource, lane string, number int) (videoTarget, int) {
	theme, code := s.videoTheme(loop, lane)
	repo := loop.Loop.Repo.ID
	switch {
	case code != 0:
		return videoTarget{}, code
	case !theme.TakesVideo() || strings.HasPrefix(repo, localPrefix) || !slices.Contains(prNumbers(theme), number):
		return videoTarget{}, http.StatusBadRequest
	}
	return videoTarget{repo, number}, 0
}

func (s *Server) videoTheme(loop boardview.LoopSource, lane string) (boardview.Theme, int) {
	snap, err := loop.Read()
	if err != nil {
		return boardview.Theme{}, http.StatusServiceUnavailable
	}
	view := s.of(loop.Loop.Key).view.View(snap, s.Now())
	themes := append(slices.Clone(view.Themes), view.Past...)
	at := slices.IndexFunc(themes, func(t boardview.Theme) bool { return t.Lane == lane })
	if at < 0 {
		return boardview.Theme{}, http.StatusNotFound
	}
	return themes[at], 0
}

func videoRefused(why pulls.VideoRefusal) (int, any) {
	return http.StatusConflict, said(string(why))
}

func (s *Server) chooseVideo(target videoTarget) (int, any) {
	// WHY: 作業中と分かるのに窓を開くと、選んだ後で断ることになる
	if job, _ := s.Video.Job(target.repo, target.number); job.Working {
		return videoRefused(pulls.VideoBusy)
	}
	path, err := s.PickVideo()
	if err != nil {
		s.sayError(err)
		return http.StatusInternalServerError, said(failed)
	}
	if path == "" {
		return http.StatusOK, said(videoCanceled)
	}
	return s.chosen(target)(s.Video.Choose(target.repo, target.number, path))
}

func (s *Server) chosen(target videoTarget) func(pullflow.VideoReview, pulls.VideoRefusal) (int, any) {
	return func(review pullflow.VideoReview, why pulls.VideoRefusal) (int, any) {
		if why != pulls.VideoAccepted {
			return videoRefused(why)
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.picks == nil {
			s.picks = map[string]videoTarget{}
		}
		s.picks[review.Pick] = target
		return http.StatusOK, review
	}
}

func (s *Server) pickedFor(pick string, target videoTarget) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.picks[pick] == target
}

func (s *Server) startVideo(work func(context.Context), why pulls.VideoRefusal) (int, any) {
	if why != pulls.VideoAccepted {
		return videoRefused(why)
	}
	s.videoQueue() <- work
	return http.StatusAccepted, said(started)
}

func (s *Server) videoQueue() chan func(context.Context) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.videos == nil {
		s.videos = make(chan func(context.Context), videoQueued)
	}
	return s.videos
}

// WHY: 要求の context で動かすと、窓を閉じたときに途中で切れる。呼ぶ側はアプリの寿命で回す
func (s *Server) RunVideos(ctx context.Context) {
	queue := s.videoQueue()
	var running errgroup.Group
	running.SetLimit(videoRuns)
	for {
		select {
		case <-ctx.Done():
			if err := running.Wait(); err != nil {
				s.sayError(err)
			}
			return
		case work := <-queue:
			running.Go(func() error {
				work(ctx)
				return nil
			})
		}
	}
}

// WHY: Mac の終了は Run が戻らないので、終了の合図で呼ばないと手元の写しが残る
func (s *Server) CloseVideos() {
	if s.Video != nil {
		s.Video.Close()
	}
}

func (s *Server) videoRead(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == videoFilePath {
		s.videoFile(w, r)
		return
	}
	code, value := s.videoStatus(r)
	s.json(w, code, value)
}

func (s *Server) videoStatus(r *http.Request) (int, any) {
	loop, ok := s.loopOf(r.URL.Query().Get("loop"))
	if !ok {
		return http.StatusNotFound, said(refused)
	}
	theme, code := s.videoTheme(loop, r.URL.Query().Get("lane"))
	if code != 0 {
		return code, said(refused)
	}
	out := videoStates{Schema: boardview.Schema, Jobs: []videoState{}}
	for _, number := range prNumbers(theme) {
		if job, has := s.Video.Job(loop.Loop.Repo.ID, number); has {
			out.Jobs = append(out.Jobs, videoState{number, job})
		}
	}
	return http.StatusOK, out
}

// WHY: 道は受けず、推測できない番号の写しだけを返す
func (s *Server) videoFile(w http.ResponseWriter, r *http.Request) {
	path, ok := s.Video.Copied(r.URL.Query().Get("pick"))
	if !ok {
		s.reply(w, http.StatusNotFound, refused)
		return
	}
	s.media(w, r, path, "video/mp4")
}

// WHY: ServeContent が範囲つきの読みに答える。スマホの再生と場面への移動はこれを使う
func (s *Server) media(w http.ResponseWriter, r *http.Request, path, kind string) {
	f, err := os.Open(path)
	if err != nil {
		s.sayError(err)
		s.reply(w, http.StatusNotFound, refused)
		return
	}
	defer func() {
		_ = f.Close() // WHY: 読むだけのファイル。閉じる誤りで失う物は無い
	}()
	w.Header().Set("Content-Type", kind)
	w.Header().Set("Cache-Control", "no-store")
	http.ServeContent(w, r, "", time.Time{}, f)
}

// WHY: 番号の動画がこの PR の物でないと、別の PR に付く。写すのは付けるロックを持つ間だけ
func (s *Server) chooseMade(target videoTarget, id string) (int, any) {
	studio, err := s.Studio()
	if err != nil {
		return s.makeFailed(err)
	}
	if !s.holdsPull(studio, id, target) {
		return http.StatusConflict, said(string(videomake.RefusedStale))
	}
	held, done, why, err := studio.Flow.Attach(id)
	switch {
	case err != nil:
		return s.makeFailed(err)
	case why != videomake.Accepted:
		return http.StatusConflict, said(string(why))
	}
	defer s.settle(done, false)
	made := pullflow.VideoMade{Dir: filepath.Join(held.Dir, "copy"), Head: held.Head, Hold: s.holdMade(studio, id)}
	return s.chosen(target)(s.Video.ChooseMade(target.repo, target.number, held.Video, made))
}

func (s *Server) holdMade(studio *makework.Studio, id string) func() (func(bool), pulls.VideoRefusal) {
	return func() (func(bool), pulls.VideoRefusal) {
		_, done, why, err := studio.Flow.Attach(id)
		switch {
		case err != nil:
			s.sayError(err)
		case why == videomake.RefusedStale:
			return nil, pulls.VideoNoPick
		case why == videomake.Accepted:
			return func(attached bool) {
				s.settle(done, attached)
				s.sweepEngine(studio)
			}, pulls.VideoAccepted
		}
		return nil, pulls.VideoBusy
	}
}

func (s *Server) settle(done func(bool) error, attached bool) {
	if err := done(attached); err != nil {
		s.sayError(err)
	}
}

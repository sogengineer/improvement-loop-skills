//declscope:core

package boardhttp

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardview"
	"github.com/sogengineer/improvement-loop-skills/internal/board/domain/videomake"
	"github.com/sogengineer/improvement-loop-skills/internal/board/infrastructure/makework"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

// WHY: /video はアプリだけの口で付ける・外すを持つので、ブラウザ版にも開く作る側は別の口にする
const (
	makePath       = "/make"
	makeStatusPath = "/make.json"
	makeFilePath   = "/make.mp4"
	makeVoicePath  = "/make.wav"

	makeAsk      = "ask"
	makeRemake   = "remake"
	makeContinue = "continue"
	makeStop     = "stop"
	makeDrop     = "drop"
	makeVoices   = "voices"
	makeSample   = "sample"

	notReady      = "not_ready"
	sampleReady   = "ready"
	samplePending = "preparing"
)

var makeReads = []string{makeStatusPath, makeFilePath, makeVoicePath}

// WHY: 場所・コマンド・声のエンジンの宛先の欄を持たせない。注文の中の知らない欄も断る
type makeAsked struct {
	Lane    string          `json:"lane"`
	Act     string          `json:"act"`
	Number  int             `json:"number"`
	ID      string          `json:"id"`
	Order   json.RawMessage `json:"order"`
	Speaker string          `json:"speaker"`
	Speed   float64         `json:"speed"`
}

type makeNeed struct {
	Name string `json:"name"`
	Fix  string `json:"fix"`
}

type makeAnswer struct {
	Result string           `json:"result"`
	Needs  []makeNeed       `json:"needs"`
	Faults []makework.Fault `json:"faults"`
}

type makeFailure struct {
	Kind      videomake.Kind `json:"kind"`
	Field     string         `json:"field"`
	Message   string         `json:"message"`
	Resumable bool           `json:"resumable"`
}

// WHY: ループの設定の場所は手元の道なので、画面には key だけを返す
type makeJob struct {
	ID      string          `json:"id"`
	Head    string          `json:"head"`
	Loop    string          `json:"loop"`
	Repo    string          `json:"repo"`
	Number  int             `json:"number"`
	Order   json.RawMessage `json:"order"`
	Failure *makeFailure    `json:"failure"`
	Notes   json.RawMessage `json:"notes"`
	// WHY: 作っている間の作りかけだけが値を持つ。止まった後に時間が進み続けると、動いて見える
	Progress *makework.Progress `json:"progress"`
}

type makeState struct {
	Schema int                `json:"schema"`
	Status videomake.Status   `json:"status"`
	Made   *makeJob           `json:"made"`
	Next   *makeJob           `json:"next"`
	Last   *makeJob           `json:"last"`
	Voices makework.VoiceList `json:"voices"`
}

type makeVoiceReply struct {
	Result string             `json:"result"`
	Why    string             `json:"why"`
	Voices makework.VoiceList `json:"voices"`
}

func (s *Server) makeWrite(ctx context.Context, key string, body []byte, language message.Language) (int, any) {
	var asked makeAsked
	if !decode(body, &asked) {
		return http.StatusBadRequest, said(refused)
	}
	studio, err := s.Studio()
	if err != nil {
		return s.makeFailed(err)
	}
	switch asked.Act {
	// WHY: やめると消すは番号だけで受ける。要求やループが一覧から消えても消せるようにする
	case makeStop, makeDrop:
		end := studio.Flow.Stop
		if asked.Act == makeDrop {
			end = studio.Flow.Drop
		}
		why, err := end(asked.ID)
		s.sweepEngine(studio)
		return s.makeDone(http.StatusOK, recorded)(why, err)
	case makeVoices, makeSample:
		return s.voice(ctx, studio, asked)
	case makeAsk, makeRemake, makeContinue:
	default:
		return http.StatusBadRequest, said(refused)
	}
	loop, ok := s.loopOf(key)
	if !ok {
		return http.StatusNotFound, said(refused)
	}
	target, code := s.videoTargetOf(loop, asked.Lane, asked.Number)
	if code != 0 {
		return code, said(refused)
	}
	// WHY: 画面に出した PR と別の PR の動画に、作り直しや続きが効かないようにする
	if asked.Act != makeAsk && !s.holdsPull(studio, asked.ID, target) {
		return http.StatusConflict, said(string(videomake.RefusedStale))
	}
	if asked.Act == makeContinue {
		return s.makeAnswered(language)(studio.Continue(asked.ID))
	}
	order, err := makework.ParseOrder(asked.Order)
	if err != nil {
		return http.StatusBadRequest, said(refused)
	}
	if asked.Act == makeRemake {
		return s.makeAnswered(language)(studio.Remake(ctx, asked.ID, order))
	}
	return s.makeAnswered(language)(studio.Ask(ctx, videomake.NewTarget(loop.Config, target.repo, target.number), order))
}

// WHY: 片付けと付け終わりの後は声を使わないので、番が落ちて残った声のエンジンをここで止める
func (s *Server) sweepEngine(studio *makework.Studio) {
	if err := studio.SweepEngine(); err != nil {
		s.sayError(err)
	}
}

func (s *Server) refusal(g guard, r *http.Request) int {
	if code := g.refuse(r); code != 0 {
		return code
	}
	if slices.Contains(g.access.Names, TailnetName{host: r.Host}) && s.fromThisMachineWhileMaking(r) {
		return http.StatusForbidden
	}
	return 0
}

// WHY: 作業中のエージェントは番号を断っても .ts.net の名で戻れるので、この機械が元の要求は断る
func (s *Server) fromThisMachineWhileMaking(r *http.Request) bool {
	if s.Studio == nil {
		return false
	}
	own, err := net.InterfaceAddrs()
	if err != nil {
		s.sayError(err)
	}
	forwarded := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	if !slices.ContainsFunc(own, func(a net.Addr) bool {
		at, ok := a.(*net.IPNet)
		return ok && slices.ContainsFunc(forwarded, func(from string) bool { return at.IP.Equal(net.ParseIP(strings.TrimSpace(from))) })
	}) {
		return false
	}
	studio, err := s.Studio()
	if err != nil {
		s.sayError(err)
		return true
	}
	return studio.Flow.Store.Working()
}

func (s *Server) makeFailed(err error) (int, any) {
	s.sayError(err)
	return http.StatusInternalServerError, said(failed)
}

func (s *Server) makeDone(code int, word string) func(videomake.Refusal, error) (int, any) {
	return func(why videomake.Refusal, err error) (int, any) {
		switch {
		case err != nil:
			return s.makeFailed(err)
		case why != videomake.Accepted:
			return http.StatusConflict, said(string(why))
		}
		return code, said(word)
	}
}

func (s *Server) makeAnswered(language message.Language) func(makework.Answer, error) (int, any) {
	return func(answer makework.Answer, err error) (int, any) {
		switch {
		case err != nil:
			return s.makeFailed(err)
		case len(answer.Needs)+len(answer.Faults) == 0:
			return s.makeDone(http.StatusAccepted, started)(answer.Refused, nil)
		}
		needs := []makeNeed{}
		for _, n := range answer.Needs {
			needs = append(needs, makeNeed{Name: n.Name, Fix: n.Fix.In(language)})
		}
		return http.StatusConflict, makeAnswer{Result: notReady, Needs: needs, Faults: answer.Faults}
	}
}

func (s *Server) holdsPull(studio *makework.Studio, id string, target videoTarget) bool {
	state, err := studio.Flow.Store.Load()
	if err != nil {
		s.sayError(err)
		return false
	}
	job, has := state.Next()
	if !has || job.ID() != id {
		job, has = state.Made()
	}
	return has && job.ID() == id && job.Target().Repo() == target.repo && job.Target().Number() == target.number
}

func sampleKey(speaker string, speed float64) string {
	return speaker + "\x00" + strconv.FormatFloat(speed, 'f', -1, 64)
}

// WHY: 一覧はエンジンが動いた時にしか控えられないので、控えが無ければ声の番号なしのサンプルを頼んで起こす
func (s *Server) voice(ctx context.Context, studio *makework.Studio, asked makeAsked) (int, any) {
	list, err := studio.Voices(ctx)
	if err != nil {
		s.sayError(err)
	}
	reply := makeVoiceReply{Result: samplePending, Voices: list}
	speaker, speed := asked.Speaker, asked.Speed
	switch {
	case len(list.Voices) == 0:
		speaker, speed = "", 1
	case asked.Act == makeVoices:
		return http.StatusOK, makeVoiceReply{Result: sampleReady, Voices: list}
	case speed <= 0 || !slices.ContainsFunc(list.Voices, func(v makework.Voice) bool { return v.Speaker == speaker }):
		return http.StatusBadRequest, said(refused)
	}
	sample, err := studio.Sample(speaker, speed)
	if err != nil {
		return s.makeFailed(err)
	}
	reply.Why = sample.Failed
	switch {
	case sample.Path != "":
		// WHY: 読む口で作り始めると外のページから起こせるので、作るのは書く口だけにして場所を控える
		s.heard.Store(sampleKey(speaker, speed), sample.Path)
		reply.Result = sampleReady
	case sample.Failed != "":
		reply.Result = failed
	}
	return http.StatusOK, reply
}

// WHY: 読む口は合言葉を付けられない再生からも呼ぶので、別のページからと分かる要求だけを断る
func (g guard) foreign(r *http.Request) bool {
	if site := r.Header.Values("Sec-Fetch-Site"); len(site) > 0 && !slices.Equal(site, []string{"same-origin"}) && !slices.Equal(site, []string{"none"}) {
		return true
	}
	return len(r.Header.Values("Origin")) > 0 && !g.sameOrigin(r)
}

func (s *Server) makeRead(w http.ResponseWriter, r *http.Request, g guard) {
	if g.foreign(r) {
		s.reply(w, http.StatusForbidden, refused)
		return
	}
	if r.URL.Path == makeVoicePath {
		speed, err := strconv.ParseFloat(r.URL.Query().Get("speed"), 64)
		path, ok := s.heard.Load(sampleKey(r.URL.Query().Get("speaker"), speed))
		if err != nil || !ok {
			s.reply(w, http.StatusNotFound, refused)
			return
		}
		s.media(w, r, path.(string), "audio/wav")
		return
	}
	studio, err := s.Studio()
	if err != nil {
		s.sayError(err)
		s.reply(w, http.StatusInternalServerError, failed)
		return
	}
	if r.URL.Path == makeStatusPath {
		code, value := s.makeStatus(studio)
		s.json(w, code, value)
		return
	}
	path, found, err := studio.Flow.Video(r.URL.Query().Get("id"))
	if err != nil {
		s.sayError(err)
	}
	if !found {
		s.reply(w, http.StatusNotFound, refused)
		return
	}
	s.media(w, r, path, "video/mp4")
}

func (s *Server) makeStatus(studio *makework.Studio) (int, any) {
	state, status, err := studio.Flow.Look()
	if err != nil {
		return s.makeFailed(err)
	}
	loops := s.Loops()
	job := func(j videomake.Job, has bool) *makeJob {
		if !has {
			return nil
		}
		t := j.Target()
		out := &makeJob{ID: j.ID(), Head: j.Head(), Repo: t.Repo(), Number: t.Number(), Order: j.Order().Raw(), Notes: j.Notes()}
		if i := slices.IndexFunc(loops, func(l boardview.LoopSource) bool { return l.Config == t.Loop() }); i >= 0 {
			out.Loop = loops[i].Loop.Key
		}
		if f := j.Failure(); f != nil {
			out.Failure = &makeFailure{f.Kind(), f.Field(), f.Message(), f.Resumable()}
		}
		return out
	}
	next := job(state.Next())
	if status == videomake.StatusWorking || status == videomake.StatusRemaking {
		next.Progress = studio.Progress(next.ID)
	}
	return http.StatusOK, makeState{Schema: boardview.Schema, Status: status, Made: job(state.Made()), Next: next,
		Last: job(state.Last()), Voices: studio.KeptVoices()}
}

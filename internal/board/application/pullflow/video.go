//declscope:core

// WHY: Flow は本人確認とマージの順を守る物。動画は判定に関わらず、混ぜると性質の試験の対象が広がる
package pullflow

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"sync"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardview"
	"github.com/sogengineer/improvement-loop-skills/internal/board/domain/pulls"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

type VideoAct string

const (
	VideoAttach VideoAct = "attach"
	VideoRemove VideoAct = "remove"
)

const (
	videoAsks = 5
	pickBytes = 16
)

type VideoGitHub interface {
	Fresh(repo string, number int) (boardview.Pull, bool)
	// WHY: 控えの値を返すと、間に入った直しを見落とす
	PullBody(repo string, number int) (pulls.VideoBody, bool)
	CanAttach() bool
	// WHY: 本文の ![](名) は file の名と同じでないと、gh が動画の URL に替えない
	Attach(repo string, number int, body, file string) error
	WriteBody(repo string, number int, body string) error
}

type VideoFiles interface {
	Inspect(path string) (size int64, start []byte, err error)
	Whole(path string) bool
	// WHY: 見直した物と上げる物を同じにするため、自分だけが読める所に写す
	Copy(path string) (string, error)
	Drop(file string)
}

type VideoReview struct {
	Pick   string `json:"pick"`
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	Public bool   `json:"public"`
}

type VideoJob struct {
	Act VideoAct `json:"act"`
	// WHY: 返事を失った画面が、前の仕事の結果と今回の結果を見分ける
	Turn    int                `json:"turn"`
	Working bool               `json:"working"`
	Result  pulls.VideoResult  `json:"result"`
	Others  pulls.VideoOthers  `json:"others"`
	Refused pulls.VideoRefusal `json:"refused"`
	Said    string             `json:"said"`
	// WHY: 返事の無かった外すを押し直すと、前の読みと比べないと別の直しを見落とす
	before *pulls.VideoBody
	// WHY: 確かめ直して別の動画を外す押しに、前の動画の読みを持ち越さない
	seen string
}

type videoKey struct {
	repo   string
	number int
}

type videoPick struct {
	key  videoKey
	file string
	// WHY: 確かめの窓で見せた公開の範囲と動画。上げる直前に違えば、見直した前提が崩れている
	public bool
	marked string
	// WHY: 上げる直前の読みと送った本文。押し直しで、前の試行が書けていたかをこれと比べる
	tried *pulls.VideoBody
	sent  string
}

type VideoFlow struct {
	GitHub VideoGitHub
	Files  VideoFiles
	Wait   func(ctx context.Context, span domain.Span) error

	mu    sync.Mutex
	picks map[string]*videoPick
	jobs  map[videoKey]VideoJob
	turns int
}

func videoHeading(language message.Language) string {
	return message.New("解説動画", "Explainer video").In(language)
}

// WHY: path はアプリの選ぶ窓が返した物だけを渡す。画面から受けると手元のどのファイルも上げられる
func (f *VideoFlow) Choose(repo string, number int, path string) (VideoReview, pulls.VideoRefusal) {
	key := videoKey{repo, number}
	if _, refused := f.inspect(path); refused != pulls.VideoAccepted {
		return VideoReview{}, refused
	}
	body, ok := f.GitHub.PullBody(repo, number)
	if !ok {
		return VideoReview{}, pulls.VideoUnreadable
	}
	if refused := f.refusal(body, VideoAttach); refused != pulls.VideoAccepted {
		return VideoReview{}, refused
	}
	file, err := f.Files.Copy(path)
	if err != nil {
		return VideoReview{}, pulls.VideoUnreadable
	}
	// WHY: 確かめてから写すまでに元のファイルは替わりうるので、上げる写しを確かめ直す
	size, refused := f.inspect(file)
	if refused == pulls.VideoAccepted && !f.Files.Whole(file) {
		refused = pulls.VideoNotMP4
	}
	if refused != pulls.VideoAccepted {
		f.Files.Drop(file)
		return VideoReview{}, refused
	}
	public := !body.Private()
	id, ok := f.keep(&videoPick{key: key, file: file, public: public, marked: pulls.VideoMarked(body.Text())})
	if !ok {
		f.Files.Drop(file)
		return VideoReview{}, pulls.VideoBusy
	}
	// WHY: 元の名は表示だけに使う。フォルダの道を画面へ出さない
	return VideoReview{Pick: id, Name: filepath.Base(path), Size: size, Public: public}, pulls.VideoAccepted
}

func (f *VideoFlow) inspect(path string) (int64, pulls.VideoRefusal) {
	size, start, err := f.Files.Inspect(path)
	if err != nil {
		return 0, pulls.VideoUnreadable
	}
	return size, pulls.CheckVideoFile(size, start)
}

func (f *VideoFlow) refusal(body pulls.VideoBody, act VideoAct) pulls.VideoRefusal {
	switch state, _ := pulls.VideoIn(body.Text()); {
	case body.Closed():
		return pulls.VideoClosed
	case state == pulls.VideoBroken:
		return pulls.VideoMarksBad
	case act == VideoAttach && !f.GitHub.CanAttach():
		return pulls.VideoOldGH
	}
	return pulls.VideoAccepted
}

func (f *VideoFlow) keep(pick *videoPick) (string, bool) {
	raw := make([]byte, pickBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", false
	}
	id := hex.EncodeToString(raw)
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.jobs[pick.key].Working {
		return "", false
	}
	if f.picks == nil {
		f.picks = map[string]*videoPick{}
	}
	// WHY: 一度上げた写しを選び直しで消すと、やめた後の「もう一度」が前の試行を確かめられない
	f.dropLocked(pick.key, func(_ string, old *videoPick) bool { return old.tried != nil })
	f.picks[id] = pick
	return id, true
}

func (f *VideoFlow) Cancel(id string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if kept := f.picks[id]; kept != nil && !f.jobs[kept.key].Working {
		f.Files.Drop(kept.file)
		delete(f.picks, id)
	}
}

func (f *VideoFlow) Copied(id string) (string, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	kept := f.picks[id]
	if kept == nil {
		return "", false
	}
	return kept.file, true
}

// WHY: 返す仕事は画面の要求の ctx で回さない。要求で回すと、窓を閉じたときに途中で切れる
func (f *VideoFlow) Attach(id string, language message.Language) (func(context.Context), pulls.VideoRefusal) {
	f.mu.Lock()
	defer f.mu.Unlock()
	kept := f.picks[id]
	if kept == nil {
		return nil, pulls.VideoNoPick
	}
	heading := videoHeading(language)
	work, refused := f.startLocked(kept.key, VideoJob{Act: VideoAttach}, func(ctx context.Context) VideoJob { return f.attach(ctx, kept, heading) })
	if refused == pulls.VideoAccepted {
		f.dropLocked(kept.key, func(other string, _ *videoPick) bool { return other == id })
	}
	return work, refused
}

// WHY: mu を持たずに呼ぶと、選びの表が壊れる
func (f *VideoFlow) dropLocked(key videoKey, spare func(string, *videoPick) bool) {
	for id, kept := range f.picks {
		if kept.key == key && !spare(id, kept) {
			f.Files.Drop(kept.file)
			delete(f.picks, id)
		}
	}
}

// WHY: 画面は見た動画をこの値で返す。本文を丸ごと送らせると、長い本文で送る口の上限を超える
func VideoSeen(body string) string {
	sum := sha256.Sum256([]byte(pulls.VideoMarked(body)))
	return hex.EncodeToString(sum[:])
}

// WHY: seen は確かめの窓で見た動画。無いと、窓を開いた後に付いた別の動画を消す
func (f *VideoFlow) Remove(repo string, number int, seen string) (func(context.Context), pulls.VideoRefusal) {
	f.mu.Lock()
	defer f.mu.Unlock()
	key := videoKey{repo, number}
	started := VideoJob{Act: VideoRemove, seen: seen}
	if last := f.jobs[key]; last.Act == VideoRemove && last.Result != pulls.VideoDone && last.seen == seen {
		started.before = last.before
	}
	return f.startLocked(key, started, func(ctx context.Context) VideoJob { return f.remove(ctx, key, seen, started.before) })
}

// WHY: 確かめと受け付けを同じ鍵の中で行う。離すと、同じ PR への2つが同時に走る
func (f *VideoFlow) startLocked(key videoKey, started VideoJob, do func(context.Context) VideoJob) (func(context.Context), pulls.VideoRefusal) {
	if f.jobs[key].Working {
		return nil, pulls.VideoBusy
	}
	if f.jobs == nil {
		f.jobs = map[videoKey]VideoJob{}
	}
	f.turns++
	started.Working, started.Turn = true, f.turns
	f.jobs[key] = started
	return func(ctx context.Context) {
		job := do(ctx)
		job.Act, job.Turn, job.seen = started.Act, started.Turn, started.seen
		f.finish(key, job)
	}, pulls.VideoAccepted
}

func (f *VideoFlow) Job(repo string, number int) (VideoJob, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	job, has := f.jobs[videoKey{repo, number}]
	return job, has
}

// WHY: アプリを閉じるときに呼ばないと、手元の写しが残る
func (f *VideoFlow) Close() {
	f.mu.Lock()
	defer f.mu.Unlock()
	for id, kept := range f.picks {
		f.Files.Drop(kept.file)
		delete(f.picks, id)
	}
}

func (f *VideoFlow) finish(key videoKey, job VideoJob) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.jobs[key] = job
	if job.Act != VideoAttach || job.Result != pulls.VideoDone {
		return
	}
	f.dropLocked(key, func(string, *videoPick) bool { return false })
}

// WHY: URL が変わっただけでは、別の人の動画を自分の物と数える。failed は gh が失敗で終わった印
func uploaded(before, after pulls.VideoBody, sent, file string, failed bool) (done, sure bool) {
	url := attachedURL(after.Text())
	if url == "" || url == attachedURL(before.Text()) || !pulls.SameUpload(sent, after.Text(), file) {
		return false, true
	}
	if !failed {
		return true, true
	}
	return pulls.OwnWrite(before, after)
}

func attachedURL(body string) string {
	_, url := pulls.VideoIn(body)
	return url
}

func (f *VideoFlow) attach(ctx context.Context, pick *videoPick, heading string) VideoJob {
	repo, number, tried := pick.key.repo, pick.key.number, pick.tried
	before, ok := f.GitHub.PullBody(repo, number)
	if !ok {
		if tried != nil {
			return VideoJob{Result: pulls.VideoUnknown}
		}
		return VideoJob{Result: pulls.VideoUnchanged, Refused: pulls.VideoUnreadable}
	}
	// WHY: 返事が無くても書けていることがある。確かめずに上げ直すと2つ目が上がる
	if tried != nil {
		switch done, sure := uploaded(*tried, before, pick.sent, filepath.Base(pick.file), true); {
		case done:
			f.GitHub.Fresh(repo, number)
			return outcome(*tried, before, true, nil)
		case !sure:
			f.GitHub.Fresh(repo, number)
			return VideoJob{Result: pulls.VideoUnknown}
		}
		if !pulls.Untouched(*tried, before) {
			f.GitHub.Fresh(repo, number)
			return stale(*tried, before)
		}
	}
	if refused := f.refusalBeforeUpload(pick, before); refused != pulls.VideoAccepted {
		return VideoJob{Result: pulls.VideoUnchanged, Refused: refused}
	}
	body, ok := pulls.WithVideo(before.Text(), before.Head(), heading, filepath.Base(pick.file))
	if !ok {
		return VideoJob{Result: pulls.VideoUnchanged, Refused: pulls.VideoMarksBad}
	}
	pick.tried, pick.sent = &before, body
	sent := f.GitHub.Attach(repo, number, body, pick.file)
	after, ok := f.reread(ctx, pick.key)
	if !ok {
		return VideoJob{Result: pulls.VideoUnknown}
	}
	done, sure := uploaded(before, after, body, filepath.Base(pick.file), sent != nil)
	if !sure {
		return VideoJob{Result: pulls.VideoUnknown}
	}
	return outcome(before, after, done, sent)
}

func (f *VideoFlow) refusalBeforeUpload(pick *videoPick, before pulls.VideoBody) pulls.VideoRefusal {
	switch refused := f.refusal(before, VideoAttach); {
	case refused != pulls.VideoAccepted:
		return refused
	case !pick.public && !before.Private():
		return pulls.VideoNowPublic
	case pulls.VideoMarked(before.Text()) != pick.marked:
		return pulls.VideoChanged
	}
	return pulls.VideoAccepted
}

// WHY: 前の試行の後に何かが起きた押し直しは書かない。外された動画を付け直し、別の動画を消しうる
func stale(tried, now pulls.VideoBody) VideoJob {
	state, _ := pulls.VideoIn(now.Text())
	return VideoJob{
		Result:  pulls.VideoResultOf(false, now.Text() != tried.Text(), state),
		Others:  pulls.OtherEdits(tried, now, false),
		Refused: pulls.VideoChanged,
	}
}

func (f *VideoFlow) remove(ctx context.Context, key videoKey, seen string, last *pulls.VideoBody) VideoJob {
	before, ok := f.GitHub.PullBody(key.repo, key.number)
	if !ok {
		return VideoJob{Result: pulls.VideoUnchanged, Refused: pulls.VideoUnreadable, before: last}
	}
	if refused := f.refusal(before, VideoRemove); refused != pulls.VideoAccepted {
		return VideoJob{Result: pulls.VideoUnchanged, Refused: refused, before: last}
	}
	if state, _ := pulls.VideoIn(before.Text()); state == pulls.VideoNone {
		f.GitHub.Fresh(key.repo, key.number)
		if last != nil {
			return outcome(*last, before, true, nil)
		}
		return VideoJob{Result: pulls.VideoDone}
	}
	if last != nil && !pulls.Untouched(*last, before) {
		f.GitHub.Fresh(key.repo, key.number)
		return stale(*last, before)
	}
	if VideoSeen(before.Text()) != seen {
		f.GitHub.Fresh(key.repo, key.number)
		return VideoJob{Result: pulls.VideoUnchanged, Refused: pulls.VideoChanged}
	}
	body, _ := pulls.WithoutVideo(before.Text()) // WHY: 壊れた目印は上で断っている
	sent := f.GitHub.WriteBody(key.repo, key.number, body)
	after, ok := f.reread(ctx, key)
	if !ok {
		return VideoJob{Result: pulls.VideoUnknown, before: &before}
	}
	state, _ := pulls.VideoIn(after.Text())
	job := outcome(before, after, state == pulls.VideoNone, sent)
	job.before = &before
	return job
}

// WHY: gh が失敗で終わっても本文だけ書けていることがあるので、返事でなく読み直した本文で決める
func (f *VideoFlow) reread(ctx context.Context, key videoKey) (pulls.VideoBody, bool) {
	defer f.GitHub.Fresh(key.repo, key.number)
	for asked := 1; ; asked++ {
		body, ok := f.GitHub.PullBody(key.repo, key.number)
		if ok || asked == videoAsks || f.Wait(ctx, askEvery) != nil {
			return body, ok
		}
	}
}

func outcome(before, after pulls.VideoBody, done bool, sent error) VideoJob {
	state, _ := pulls.VideoIn(after.Text())
	changed := after.Text() != before.Text()
	job := VideoJob{Result: pulls.VideoResultOf(done, changed, state)}
	if !done && sent != nil {
		job.Said = sent.Error()
	}
	if done || changed {
		job.Others = pulls.OtherEdits(before, after, job.Result != pulls.VideoUnchanged)
	}
	return job
}

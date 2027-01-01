//declscope:core

package pullflow

import (
	"context"
	"path/filepath"

	"github.com/sogengineer/improvement-loop-skills/internal/board/domain/pulls"
)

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
	head := pick.made.Head
	if head == "" {
		head = before.Head()
	}
	body, ok := pulls.WithVideo(before.Text(), head, heading, filepath.Base(pick.file))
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

//declscope:core

package pullflow

import (
	"slices"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardview"
	"github.com/sogengineer/improvement-loop-skills/internal/board/domain/pulls"
)

const (
	actApprove  = "approve"
	actWithdraw = "withdraw"
	actReady    = "ready"
	actDraft    = "draft"

	actRecorded = "recorded"
)

func (f *Flow) Act(loop, lane, act string, seen []Seen) string {
	if _, ok := f.waiting(loop, lane, seen); !ok {
		return string(pulls.ResultRefused)
	}
	switch act {
	case actApprove:
		return f.approve(seen)
	case actWithdraw:
		sending := func(s Seen) bool {
			return slices.ContainsFunc(seen, func(o Seen) bool { return o.Repo == s.Repo && o.Number == s.Number })
		}
		return f.unlessSending(sending, func() string {
			return f.write(pulls.KindWithdraw, seen, make([]string, len(seen)))
		})
	case actReady:
		return f.switchAll(seen, false)
	case actDraft:
		return f.switchAll(seen, true)
	}
	return string(pulls.ResultRefused)
}

func (f *Flow) SwitchApprove(repo string, write func() error) string {
	return f.unlessSending(func(s Seen) bool { return s.Repo == repo }, func() string {
		if write() != nil {
			return string(pulls.ResultFailed)
		}
		return actRecorded
	})
}

// WHY: 断るかの確かめと書き込みを同じ鍵の中で行う。離すと、間に読み直しが済み、受け付けた操作が効かない
func (f *Flow) unlessSending(stops func(Seen) bool, write func() string) string {
	f.sendingMu.Lock()
	defer f.sendingMu.Unlock()
	if slices.ContainsFunc(f.sending, stops) {
		return string(pulls.ResultBusy)
	}
	return write()
}

// WHY: 全部の PR が済んでから書く。途中で書くと、失敗した操作の Approve が残る
func (f *Flow) approve(seen []Seen) string {
	for _, one := range seen {
		if stopped := f.readyToApprove(one); stopped != "" {
			return stopped
		}
	}
	patches := make([]string, len(seen))
	for i, one := range seen {
		patches[i] = f.GitHub.Patch(one.Repo, one.Base, one.Head)
	}
	return f.write(pulls.KindApprove, seen, patches)
}

func (f *Flow) readyToApprove(one Seen) string {
	pull, stopped := f.open(one)
	if stopped == "" && one.same(pull) && pull.Draft {
		pull, stopped = f.switchDraft(one, false)
	}
	if stopped == "" && !one.same(pull) {
		stopped = string(pulls.ResultMoved)
	}
	return stopped
}

func (f *Flow) open(one Seen) (boardview.Pull, string) {
	pull, ok := f.GitHub.Fresh(one.Repo, one.Number)
	switch {
	case !ok:
		return pull, string(pulls.ResultFailed)
	case pulls.State(pull.State) != pulls.StateOpen:
		return pull, string(pulls.ResultClosed)
	}
	return pull, ""
}

func (f *Flow) switchDraft(one Seen, draft bool) (boardview.Pull, string) {
	_ = f.GitHub.SetDraft(one.Repo, one.Number, draft) // WHY: 失敗を返しても変わっていることがあるので、聞き直しで決める
	pull, stopped := f.open(one)
	if stopped == "" && pull.Draft != draft {
		stopped = string(pulls.ResultFailed)
	}
	return pull, stopped
}

func (f *Flow) switchAll(seen []Seen, draft bool) string {
	for _, one := range seen {
		if _, stopped := f.open(one); stopped != "" {
			return stopped
		}
		if _, stopped := f.switchDraft(one, draft); stopped != "" {
			return stopped
		}
	}
	return actRecorded
}

func (f *Flow) write(kind pulls.Kind, seen []Seen, patches []string) string {
	for i, one := range seen {
		mark := pulls.NewMark(f.Now(), one.Repo, one.Number, kind, one.Head, patches[i]).Into(one.Base)
		if err := f.Record.Append(mark); err != nil {
			return string(pulls.ResultFailed)
		}
	}
	return actRecorded
}

//declscope:core

package pullflow

import (
	"context"
	"slices"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardview"
	"github.com/sogengineer/improvement-loop-skills/internal/board/domain/pulls"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

const (
	askEvery     = domain.Minute / 60
	conflictAsks = 20
)

const (
	approvalNone     = "none"
	approvalApproved = "approved"
	approvalChanged  = "changed"
)

// WHY: 番号の組が欠けても余っても通すと、要求の一部だけや別の PR をマージする
func (f *Flow) waiting(loop, lane string, seen []Seen) (Theme, bool) {
	theme, ok := f.Theme(loop, lane)
	if !ok || !theme.Waiting || len(seen) == 0 {
		return Theme{}, false
	}
	asked := make([]int, 0, len(seen))
	for _, one := range seen {
		if one.Repo != theme.Repo {
			return Theme{}, false
		}
		asked = append(asked, one.Number)
	}
	slices.Sort(asked)
	held := slices.Clone(theme.Numbers)
	slices.Sort(held)
	return theme, slices.Equal(asked, held) && len(slices.Compact(asked)) == len(seen)
}

// WHY: 全部の PR を確かめ終える前にマージすると、後の PR が止まったときに半分だけ main に入る
func (f *Flow) check(ctx context.Context, asked Request) pulls.Result {
	theme, ok := f.waiting(asked.Loop, asked.Lane, asked.Pulls)
	if !ok {
		return pulls.ResultRefused
	}
	needed := f.needed(asked.Pulls)
	for _, one := range asked.Pulls {
		if got := f.checkPull(ctx, theme, needed, one); got != pulls.Pass {
			return got
		}
	}
	return pulls.Pass
}

func (f *Flow) needed(seen []Seen) bool {
	return slices.ContainsFunc(seen, func(s Seen) bool { return f.Needed(s.Repo) })
}

// WHY: 確かめは数十秒かかることがあり、その間に main の取り込み・設定の切り替え・Approve の取り消しが起きうる
func (f *Flow) recheck(asked Request) pulls.Result {
	theme, ok := f.waiting(asked.Loop, asked.Lane, asked.Pulls)
	unapproved := func(one Seen) bool { return f.approval(one).State != approvalApproved }
	switch {
	case !ok:
		return pulls.ResultRefused
	case theme.Pulling:
		return pulls.ResultBusy
	case f.needed(asked.Pulls) && slices.ContainsFunc(asked.Pulls, unapproved):
		return pulls.ResultUnapproved
	}
	return pulls.Pass
}

func (f *Flow) checkPull(ctx context.Context, theme Theme, needed bool, one Seen) pulls.Result {
	var checks pulls.Checks
	for asked := 0; ; asked++ {
		pull, ok := f.GitHub.Fresh(one.Repo, one.Number)
		settled := pulls.Conflict(pull.Conflict) != pulls.ConflictUnknown
		if ok && (asked == 0 || settled) {
			checks, ok = f.GitHub.Checks(one.Repo, one.Head)
		}
		if !ok {
			return pulls.ResultUnsent
		}
		approved := needed && f.approval(one).State == approvalApproved
		facts := pulls.NewFacts(theme.Waiting, theme.Pulling).
			Seeing(pulls.State(pull.State), one.same(pull), pull.Draft, pulls.Conflict(pull.Conflict), checks).
			Direct(!pull.Queue).WithApproval(needed, approved)
		if asked == conflictAsks || !facts.AwaitsConflict() {
			return pulls.Judge(facts)
		}
		if f.Wait(ctx, askEvery) != nil {
			return pulls.ResultUnsent
		}
	}
}

func (f *Flow) approval(one Seen) boardview.Approval {
	marks, err := f.Record.Marks()
	if err != nil {
		// WHY: 読めた分だけで畳むと、後ろの取り消しを落として Approve が効きうる
		marks = nil
	}
	last, found := pulls.Approved(marks, one.Repo, one.Number)
	if !found {
		return boardview.Approval{State: approvalNone}
	}
	at := int64(last.At())
	patch := func() string { return f.GitHub.Patch(one.Repo, one.Base, one.Head) }
	if last.For(one.Base).Covers(one.Head, patch) {
		return boardview.Approval{State: approvalApproved, At: &at}
	}
	return boardview.Approval{State: approvalChanged, At: &at}
}

// WHY: ゼロ値の Theme は refused になる。PR ごとにループを並べ直さないように、引いた要求を受ける
func (f *Flow) Look(theme Theme, pull boardview.Pull) (boardview.Approval, pulls.Result) {
	held := pull.Repo == theme.Repo && slices.Contains(theme.Numbers, pull.Number)
	view := f.approval(Seen{Repo: pull.Repo, Number: pull.Number, Base: pull.Base, Head: pull.Head})
	view.Needed = f.Needed(pull.Repo)
	facts := pulls.NewFacts(held && theme.Waiting, theme.Pulling).
		Seeing(pulls.State(pull.State), true, pull.Draft, pulls.Conflict(pull.Conflict), pulls.Checks(pull.Checks)).
		Direct(!pull.Queue).WithApproval(view.Needed, view.State == approvalApproved)
	return view, pulls.Judge(facts)
}

//declscope:core

package pullflow

import (
	"context"
	"errors"
	"slices"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardview"
	"github.com/sogengineer/improvement-loop-skills/internal/board/domain/pulls"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

const (
	phaseConfirming = "confirming"
	phaseMerging    = "merging"
	phaseDone       = "done"
	phaseCanceled   = "canceled"

	mergeAsks = 20
	batchKept = 10 * domain.Minute
)

// WHY: 渡された並びは写して持つ。呼ぶ側が後で書き換えると、本人確認と違う PR をマージする
func (f *Flow) Begin(requests []Request) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.batch != nil && f.batch.EndedAt == nil {
		return false
	}
	next := &boardview.MergeBatch{ID: int64(f.Now()), Phase: phaseConfirming, Items: []boardview.MergeItem{}}
	f.queued, f.ready = nil, true
	for _, one := range requests {
		one.Pulls = slices.Clone(one.Pulls)
		f.queued = append(f.queued, one)
		next.Items = append(next.Items, boardview.MergeItem{Loop: one.Loop, Lane: one.Lane})
	}
	f.batch = next
	return true
}

// WHY: 2回呼ばれても同じ組を2回送らないように、取り出した組は残さない
func (f *Flow) take() ([]Request, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	requests, ready := f.queued, f.ready
	f.queued, f.ready = nil, false
	return requests, ready
}

func (f *Flow) Run(ctx context.Context) {
	requests, ready := f.take()
	if !ready {
		return
	}
	count := 0
	for _, one := range requests {
		count += len(one.Pulls)
	}
	if !f.Confirm(ctx, count) {
		for i := range requests {
			f.settle(i, pulls.ResultUnsent)
		}
		f.end(phaseCanceled)
		return
	}
	f.enter(phaseMerging)
	stopped := false
	for i, one := range requests {
		got := pulls.ResultUnsent
		if !stopped {
			got, stopped = f.mergeRequest(ctx, one)
		}
		f.settle(i, got)
	}
	f.end(phaseDone)
}

// WHY: 2つ目の返りが真なら、GitHub に届くか分からないので後ろの要求を送らない
func (f *Flow) mergeRequest(ctx context.Context, asked Request) (pulls.Result, bool) {
	if ctx.Err() != nil {
		return pulls.ResultUnsent, true
	}
	if got := f.check(ctx, asked); got != pulls.Pass {
		return got, got == pulls.ResultUnsent
	}
	// WHY: 読み直す前に断り始める。後にすると、間に受け付けた切り替えが、送る PR に効かない
	f.markSending(asked.Pulls)
	defer f.markSending(nil)
	if got := f.recheck(asked); got != pulls.Pass {
		return got, false
	}
	landed := pulls.ResultMerged
	for i, one := range asked.Pulls {
		got := f.mergePull(ctx, one)
		if got == pulls.ResultElsewhere {
			landed = got
		}
		if got == landed || got == pulls.ResultMerged {
			continue
		}
		stop := got == pulls.ResultUnsent || got == pulls.ResultUnsure
		if i > 0 {
			got = pulls.ResultPartial
		}
		return got, stop
	}
	return landed, false
}

func (f *Flow) mergePull(ctx context.Context, one Seen) pulls.Result {
	if ctx.Err() != nil {
		return pulls.ResultUnsent
	}
	sent := f.GitHub.Merge(one.Repo, one.Number, one.Head)
	for asked := 0; ; asked++ {
		pull, ok := f.GitHub.Fresh(one.Repo, one.Number)
		state := pulls.State(pull.State)
		switch {
		case !ok:
			return pulls.ResultUnsure
		case state == pulls.StateMerged && pull.Base != one.Base:
			return pulls.ResultElsewhere
		case state == pulls.StateMerged:
			return pulls.ResultMerged
		case sent != nil && !errors.Is(sent, ErrRefused):
			return pulls.ResultUnsure
		case sent != nil:
			return whyNotMerged(state, !one.same(pull), pulls.Conflict(pull.Conflict))
		case state != pulls.StateOpen || asked == mergeAsks || f.Wait(ctx, askEvery) != nil:
			return pulls.ResultUnsure
		}
	}
}

func whyNotMerged(state pulls.State, moved bool, conflict pulls.Conflict) pulls.Result {
	switch {
	case state == pulls.StateClosed:
		return pulls.ResultClosed
	case state != pulls.StateOpen:
		return pulls.ResultUnsure
	case moved:
		return pulls.ResultMoved
	case conflict == pulls.ConflictFound:
		return pulls.ResultConflict
	}
	return pulls.ResultFailed
}

func (f *Flow) markSending(seen []Seen) {
	f.sendingMu.Lock()
	defer f.sendingMu.Unlock()
	f.sending = seen
}

func (f *Flow) enter(phase string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.batch.Phase = phase
}

func (f *Flow) settle(i int, got pulls.Result) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.batch.Items[i].Result = got
}

func (f *Flow) end(phase string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	at := int64(f.Now())
	f.batch.Phase, f.batch.EndedAt = phase, &at
}

// WHY: 別の goroutine が読むので、中の値を指さない写しを返す
func (f *Flow) Merging() *boardview.MergeBatch {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.batch == nil {
		return nil
	}
	out := *f.batch
	out.Items = slices.Clone(f.batch.Items)
	if f.batch.EndedAt != nil {
		at := *f.batch.EndedAt
		if f.Now() >= domain.Instant(at).Add(batchKept) {
			return nil
		}
		out.EndedAt = &at
	}
	return &out
}

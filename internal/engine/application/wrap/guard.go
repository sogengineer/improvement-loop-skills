//declscope:core

// WHY: 「直した」の申告だけで受けると、直っていない穴がまた出る
package wrap

import (
	"context"
	"slices"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

const (
	guardFixed    = "fixed"
	guardRebutted = "rebutted"
	guardHigh     = "high"
	guardTries    = 2
)

type guardTrial struct {
	passed bool
	err    error
}

// WHY: 直す前を試行の始まりにすると、前の試行の直しを含んだ中身を「前」と取り違える
func (w *work) guardFixes(ctx context.Context, im *result.Implement) error {
	im.GuardRefused = nil
	if !w.d.Guarded || w.o.Slice != "" {
		return nil
	}
	high, commits := pendingHigh(w.entries, w.o.Lane), im.Commits
	if len(high) == 0 || len(commits) == 0 {
		return nil
	}
	after, err := w.d.Worktree.Head(w.o.Cwd)
	if err != nil {
		return message.Errorf("直した後の先頭を読めない: %w", "Cannot read the head after the fix: %w", err)
	}
	before, err := w.d.Worktree.Rev(w.o.Cwd, commits[0]+"^")
	if err != nil {
		return message.Errorf("直す前のコミットを読めない: %w", "Cannot read the commit before the fix: %w", err)
	}
	replies := map[string]result.FindingReply{}
	for _, r := range im.Replies {
		replies[r.Finding] = r
	}
	for _, id := range high {
		for _, why := range w.guardOne(ctx, replies[id], before, after) {
			im.GuardRefused = append(im.GuardRefused, id+": "+why.In(w.d.Language))
		}
	}
	return nil
}

func (w *work) guardOne(ctx context.Context, r result.FindingReply, before, after string) []message.Text {
	switch {
	case r.Action == guardRebutted:
		return nil
	case r.Action != guardFixed:
		return []message.Text{message.New("直したか退けたかの返答が無い", "There is no reply saying it was fixed or rebutted")}
	case r.Guard == nil && r.Lint == nil:
		return []message.Text{message.New("直しを守る試験（guard）も lint の規則（lint）も無い", "There is neither a test that protects the fix (guard) nor a lint rule (lint)")}
	}
	var whys []message.Text
	if r.Guard != nil {
		whys = append(whys, guardPair(before, after, func(c string) (bool, error) { return w.d.Checks.Guard(ctx, c, after, *r.Guard) }))
	}
	if r.Lint != nil {
		if why := guardPair(before, after, func(c string) (bool, error) { return w.d.Checks.Lint(ctx, c, after, *r.Lint) }); why != (noReason) {
			whys = append(whys, message.New("lint の規則 %s: %s", "lint rule %s: %s", r.Lint.Rule, why))
		}
	}
	return slices.DeleteFunc(whys, func(why message.Text) bool { return why == noReason })
}

// WHY: 落ちた理由が無いことを表す値。domain の外で構造体の字面から作ると lint が止める
var noReason = message.New("", "")

func guardPair(before, after string, run func(commit string) (bool, error)) message.Text {
	afterRuns := guardRuns(after, run)
	if why := guardVerdict(afterRuns, nil); why != (noReason) {
		return why
	}
	return guardVerdict(afterRuns, guardRuns(before, run))
}

func guardRuns(commit string, run func(commit string) (bool, error)) []guardTrial {
	runs := make([]guardTrial, guardTries)
	for i := range runs {
		runs[i].passed, runs[i].err = run(commit)
	}
	return runs
}

func guardVerdict(after, before []guardTrial) message.Text {
	if why := guardSettled(after, message.New("直した後", "after the fix")); why != (noReason) {
		return why
	}
	if !after[0].passed {
		return message.New("直した後の中身で通らない", "Does not pass on the contents after the fix")
	}
	if before == nil {
		return noReason
	}
	if why := guardSettled(before, message.New("直す前", "before the fix")); why != (noReason) {
		return why
	}
	if before[0].passed {
		return message.New("直す前の中身でも通る（直しを守っていない）", "Also passes on the contents before the fix (it does not protect the fix)")
	}
	return noReason
}

func guardSettled(runs []guardTrial, when message.Text) message.Text {
	if len(runs) == 0 {
		return message.New("%sの中身で回していない", "Not run on the contents %s", when)
	}
	for _, r := range runs {
		if r.err != nil {
			return message.New("%sの中身で回せない（%s）", "Cannot run on the contents %s (%s)", when, r.err)
		}
	}
	if slices.ContainsFunc(runs, func(r guardTrial) bool { return r.passed != runs[0].passed }) {
		return message.New("%sの中身で、同じ試験の結果が回すたびに違う（決定論的でない）", "On the contents %s, the same test gives a different result on each run (not deterministic)", when)
	}
	return noReason
}

func pendingHigh(entries []domain.Entry, lane string) []string {
	high := []string{}
	for _, e := range entries {
		if e.Lane() != lane || e.Kind() != domain.RunEnded {
			continue
		}
		r, ok := result.Decode(e.StepResult())
		switch {
		case e.Run().Step() == domain.StepReview && e.Decision() == domain.GateBack && ok:
			high = highOf(r)
		case e.Run().Step() == domain.StepImplement && e.Decision() == domain.GatePass:
			high = high[:0]
		}
	}
	return high
}

func highOf(r *result.Step) []string {
	if r.Review == nil {
		return nil
	}
	ids := make([]string, 0, len(r.Review.Findings))
	for _, f := range r.Review.Findings {
		if f.Severity == guardHigh {
			ids = append(ids, f.ID)
		}
	}
	return ids
}

func guardNote(l message.Language, entries []domain.Entry, lane string) string {
	for _, e := range entries {
		r, ok := result.Decode(e.StepResult())
		if ok && e.Lane() == lane && e.Kind() == domain.RunEnded && e.Run().Step() == domain.StepReview && len(highOf(r)) > 0 {
			return message.New("深刻度が高い指摘の直しを守る試験は、このループの設定に試験のコマンドが無いため、確かめていません。",
				"The tests that protect the fixes of high-severity findings were not checked, because the settings of this loop have no test command.").In(l)
		}
	}
	return ""
}

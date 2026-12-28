//declscope:core

// WHY: 「直した」の申告だけで受けると、直っていない穴がまた出る
package wrap

import (
	"context"
	"fmt"
	"slices"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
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
		return fmt.Errorf("直した後の先頭を読めない: %w", err)
	}
	before, err := w.d.Worktree.Rev(w.o.Cwd, commits[0]+"^")
	if err != nil {
		return fmt.Errorf("直す前のコミットを読めない: %w", err)
	}
	replies := map[string]result.FindingReply{}
	for _, r := range im.Replies {
		replies[r.Finding] = r
	}
	for _, id := range high {
		for _, why := range w.guardOne(ctx, replies[id], before, after) {
			im.GuardRefused = append(im.GuardRefused, id+": "+why)
		}
	}
	return nil
}

func (w *work) guardOne(ctx context.Context, r result.FindingReply, before, after string) []string {
	switch {
	case r.Action == guardRebutted:
		return nil
	case r.Action != guardFixed:
		return []string{"直したか退けたかの返答が無い"}
	case r.Guard == nil && r.Lint == nil:
		return []string{"直しを守る試験（guard）も lint の規則（lint）も無い"}
	}
	var whys []string
	if r.Guard != nil {
		whys = append(whys, guardPair(before, after, func(c string) (bool, error) { return w.d.Checks.Guard(ctx, c, after, *r.Guard) }))
	}
	if r.Lint != nil {
		if why := guardPair(before, after, func(c string) (bool, error) { return w.d.Checks.Lint(ctx, c, after, *r.Lint) }); why != "" {
			whys = append(whys, "lint の規則 "+r.Lint.Rule+": "+why)
		}
	}
	return slices.DeleteFunc(whys, func(why string) bool { return why == "" })
}

func guardPair(before, after string, run func(commit string) (bool, error)) string {
	afterRuns := guardRuns(after, run)
	if why := guardVerdict(afterRuns, nil); why != "" {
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

func guardVerdict(after, before []guardTrial) string {
	if why := guardSettled(after, "直した後"); why != "" {
		return why
	}
	if !after[0].passed {
		return "直した後の中身で通らない"
	}
	if before == nil {
		return ""
	}
	if why := guardSettled(before, "直す前"); why != "" {
		return why
	}
	if before[0].passed {
		return "直す前の中身でも通る（直しを守っていない）"
	}
	return ""
}

func guardSettled(runs []guardTrial, when string) string {
	if len(runs) == 0 {
		return when + "の中身で回していない"
	}
	for _, r := range runs {
		if r.err != nil {
			return when + "の中身で回せない（" + r.err.Error() + "）"
		}
	}
	if slices.ContainsFunc(runs, func(r guardTrial) bool { return r.passed != runs[0].passed }) {
		return when + "の中身で、同じ試験の結果が回すたびに違う（決定論的でない）"
	}
	return ""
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

func guardNote(entries []domain.Entry, lane string) string {
	for _, e := range entries {
		r, ok := result.Decode(e.StepResult())
		if ok && e.Lane() == lane && e.Kind() == domain.RunEnded && e.Run().Step() == domain.StepReview && len(highOf(r)) > 0 {
			return "深刻度が高い指摘の直しを守る試験は、このループの設定に試験のコマンドが無いため、確かめていません。"
		}
	}
	return ""
}

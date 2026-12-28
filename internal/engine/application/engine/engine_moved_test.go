//declscope:core

package engine

import (
	"fmt"
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/progress"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/step"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

const movedThemeLane = "r1/t"

type movingMain struct {
	moves int
	tree  string
	n     int
}

func (m *movingMain) outcome(o shape.Order) shape.Outcome {
	out := happy(o)
	switch o.Step {
	case domain.StepCheck:
		out.Checks[0].Tree = m.tree
		out.Result.Check.Tree = m.tree
	case domain.StepPublish:
		if m.n < m.moves {
			m.n++
			m.tree = fmt.Sprintf("T%d", m.n+1)
			out.Result = &result.Step{Publish: &result.Publish{Tree: m.tree}}
			return out
		}
		out.Result.Publish.Tree = m.tree
	}
	return out
}

func runMoving(t *testing.T, m *movingMain, limits domain.Limits) ([]domain.Entry, domain.EscalationCause) {
	t.Helper()
	f := newFakeFiles()
	e := testEngine(f)
	entries := []domain.Entry{domain.NewLoopStartedEntry(1, "go-2", "d", 1)}
	for i := 0; i < 400; i++ {
		tickets := mustTickets(t, e, entries)
		if len(tickets) == 0 {
			return entries, ""
		}
		rec, _ := domain.FoldRecord(entries)
		tk := tickets[0]
		if cause, hit := limits.ReachedIn(rec, tk.Lane, tk.Run.Step()); hit {
			return entries, cause
		}
		entries = runTicket(t, e, f, entries, tk, m.outcome)
	}
	t.Fatal("券が尽きない")
	return nil, ""
}

func TestMainMovesDoNotUsePublishTries(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		moves := rapid.IntRange(0, 12).Draw(rt, "moves")
		m := &movingMain{moves: moves, tree: "T1"}
		entries, cause := runMoving(t, m, domain.DefaultLimits())
		if cause != "" {
			rt.Fatalf("main が %d 回動いただけで上限 %s に当たった", moves, cause)
		}
		rec, _ := domain.FoldRecord(entries)
		p := progress.FoldWith(entries, Readings)
		for _, en := range entries {
			if en.Kind() == domain.RunEnded && en.Lane() == movedThemeLane && en.Run().Step() == domain.StepPublish && en.Decision() == domain.GateRedo && !en.MovedTree() {
				rt.Fatalf("木が変わった PR の公開のやり直しに、数えない印が無い: %s", en.Note())
			}
		}
		if got, want := rec.Lane(movedThemeLane).TriesAt(domain.StepPublish), p.Lane(movedThemeLane).Attempts(domain.StepPublish); got != want {
			rt.Fatalf("記録のレーンの畳み %d と進みの畳み %d の数えが違う", got, want)
		}
		if !p.Round(1).Closed() || rec.Lane(movedThemeLane).State() != domain.Closed {
			rt.Fatalf("main が %d 回動いた後に PR まで行って周が閉じていない", moves)
		}
	})
}

func TestMainMovesStillStopAtTheThemeLimit(t *testing.T) {
	m := &movingMain{moves: 1 << 20, tree: "T1"}
	entries, cause := runMoving(t, m, domain.DefaultLimits().WithThemeTries(30))
	if cause != domain.LimitReached {
		t.Fatalf("テーマ全体の上限で止まらない: %q", cause)
	}
	rec, _ := domain.FoldRecord(entries)
	if rec.Lane(movedThemeLane).TriesAt(domain.StepPublish) != 0 {
		t.Fatalf("PR の公開の試行が数えられた: %d", rec.Lane(movedThemeLane).TriesAt(domain.StepPublish))
	}
	if _, hit := domain.DefaultLimits().WithThemeTries(30).Reached(rec.Lane(movedThemeLane), domain.StepPublish); hit {
		t.Fatal("ステップの上限で止まった（テーマ全体の上限で止まるはず）")
	}
}

func TestMovedFactNeedsATreeOtherThanTheCheckedOne(t *testing.T) {
	run := domain.NewRun(domain.StepPublish, domain.NewTarget("t", ""), 1)
	p := progress.FoldWith(nil, Readings)
	v := step.Judge(run, p, step.NewPublishFacts("draft", true, "T1", "", false).WithMoved(true))
	if v.MovedTree() != "" {
		t.Fatalf("検査を一度も通っていない木に数えない印が付いた: %s", v.Why())
	}
}

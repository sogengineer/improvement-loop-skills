//declscope:core

package engine

import (
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func TestAFailedCIGoesBackToAFix(t *testing.T) {
	f := newFakeFiles()
	e := testEngine(f)
	entries := []domain.Entry{domain.NewLoopStartedEntry(1, "go-2", "d", 1)}
	failedOnce := false
	out := func(o shape.Order) shape.Outcome {
		got := happy(o)
		if o.Step == domain.StepPublish && !failedOnce {
			failedOnce = true
			got.Result = &result.Step{Publish: &result.Publish{Number: 1, State: "draft", Tree: "T1", Head: "h", Refused: wrap.CIRefusal + "check\nFAIL a.test.ts"}}
		}
		return got
	}
	var fixTask string
	for i := 0; i < 30; i++ {
		tickets := mustTickets(t, e, entries)
		if len(tickets) == 0 {
			break
		}
		tk := tickets[0]
		if tk.Lane == movedThemeLane && tk.Run.Step() == domain.StepImplement {
			fixTask = task(wrap.BriefInputs{Order: shape.Order{Round: 1, Lane: tk.Lane, Theme: "t", Step: domain.StepImplement}, Entries: entries})
		}
		entries = runTicket(t, e, f, entries, tk, out)
	}
	var ends []domain.GateDecision
	for _, en := range entries {
		if en.Kind() == domain.RunEnded && en.Lane() == movedThemeLane && en.Run().Step() == domain.StepPublish {
			ends = append(ends, en.Decision())
		}
	}
	if len(ends) != 2 || ends[0] != domain.GateBack || ends[1] != domain.GatePass {
		t.Fatalf("PR の公開の終わり %v", ends)
	}
	if !strings.HasPrefix(fixTask, "CI の落ちの直し") || !strings.Contains(fixTask, "FAIL a.test.ts") {
		t.Fatalf("直しの依頼文の仕事 %q", fixTask)
	}
}

func TestAPullMergedWhileWaitingForAFailedCIClosesTheTheme(t *testing.T) {
	f := newFakeFiles()
	e := testEngine(f)
	entries := []domain.Entry{domain.NewLoopStartedEntry(1, "go-2", "d", 1)}
	out := func(o shape.Order) shape.Outcome {
		got := happy(o)
		if o.Step == domain.StepPublish {
			got.Result = &result.Step{Publish: &result.Publish{Number: 1, State: "merged", Tree: "T1", Head: "h", Refused: wrap.CIRefusal + "check"}}
		}
		return got
	}
	for i := 0; i < 30; i++ {
		tickets := mustTickets(t, e, entries)
		if len(tickets) == 0 {
			break
		}
		entries = runTicket(t, e, f, entries, tickets[0], out)
	}
	var ends []domain.GateDecision
	for _, en := range entries {
		if en.Kind() == domain.RunEnded && en.Lane() == movedThemeLane && en.Run().Step() == domain.StepPublish {
			ends = append(ends, en.Decision())
		}
	}
	if len(ends) != 1 || ends[0] != domain.GatePass {
		t.Fatalf("PR の公開の終わり %v", ends)
	}
}

// WHY: 人が draft を外した PR には取り込みのマージコミットしか足せないので、衝突はその中で解かせる
func TestAConflictIsResolvedInsideTheMergeCommit(t *testing.T) {
	got := task(wrap.BriefInputs{Order: shape.Order{Round: 1, Lane: movedThemeLane, Theme: "t", Step: domain.StepImplement}, Conflicts: []string{"a.go"}})
	if !strings.Contains(got, "main を取り込むマージコミットの中で解く（ほかのコミットを足さない）") {
		t.Fatalf("%q", got)
	}
}

// WHY: main の取り込みのレーンはスライスの形の対象を持つので、スライスの実装の文にすると落ちた検査が渡らない
func TestAFailedCIAfterATakeInIsInTheFixTask(t *testing.T) {
	lane := movedThemeLane + "/main-1"
	refused, err := encodeResult(&result.Step{Publish: &result.Publish{Refused: wrap.CIRefusal + "check\nFAIL a.test.ts"}})
	if err != nil {
		t.Fatal(err)
	}
	back, err := domain.NewJudgedEntry(domain.NewStamp(1, 1, lane, 1), domain.NewRun(domain.StepPublish, domain.NewTarget("t", "main-1"), 1), domain.GateBack, false, refused)
	if err != nil {
		t.Fatal(err)
	}
	got := task(wrap.BriefInputs{Order: shape.Order{Round: 1, Lane: lane, Theme: "t", Slice: "main-1", Step: domain.StepImplement}, Entries: []domain.Entry{back}})
	if !strings.HasPrefix(got, "CI の落ちの直し") || !strings.Contains(got, "FAIL a.test.ts") {
		t.Fatalf("%q", got)
	}
}

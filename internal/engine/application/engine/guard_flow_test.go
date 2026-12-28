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

func TestARefusedGuardRedoesTheReviewFixWithTheReason(t *testing.T) {
	f := newFakeFiles()
	e := testEngine(f)
	entries := []domain.Entry{domain.NewLoopStartedEntry(1, "go-2", "d", 1)}
	reviews, fixes := 0, 0
	out := func(o shape.Order) shape.Outcome {
		got := happy(o)
		switch {
		case o.Step == domain.StepReview:
			reviews++
			if reviews == 1 {
				got.Result = &result.Step{Review: &result.Review{Findings: []result.Finding{{ID: "f1", Severity: "high", Location: "a.go", Evidence: "e", Text: "壊れる"}}}}
			}
		case o.Step == domain.StepImplement && o.Slice == "":
			fixes++
			if fixes == 1 {
				got.Result.Implement.GuardRefused = []string{"f1: 直す前の中身でも通る（直しを守っていない）"}
			}
		}
		return got
	}
	var tasks []string
	for i := 0; i < 40; i++ {
		tickets := mustTickets(t, e, entries)
		if len(tickets) == 0 {
			break
		}
		tk := tickets[0]
		if tk.Lane == movedThemeLane && tk.Run.Step() == domain.StepImplement {
			tasks = append(tasks, task(wrap.BriefInputs{Order: shape.Order{Round: 1, Lane: tk.Lane, Theme: "t", Step: domain.StepImplement}, Entries: entries}))
		}
		entries = runTicket(t, e, f, entries, tk, out)
	}
	var fixEnds []string
	published := false
	for _, en := range entries {
		switch {
		case en.Kind() != domain.RunEnded || en.Lane() != movedThemeLane:
		case en.Run().Step() == domain.StepImplement:
			fixEnds = append(fixEnds, string(en.Decision())+" "+en.Note())
		case en.Run().Step() == domain.StepPublish && en.Decision() == domain.GatePass:
			published = true
		}
	}
	if len(fixEnds) != 2 || !strings.HasPrefix(fixEnds[0], "redo ") || !strings.Contains(fixEnds[0], "f1: 直す前の中身でも通る") || fixEnds[1] != "pass " {
		t.Fatalf("レビューの直しの終わり %q", fixEnds)
	}
	if len(tasks) != 2 || !strings.HasPrefix(tasks[1], reviewFixTask) || !published {
		t.Fatalf("やり直しの仕事 %q・PR %v", tasks, published)
	}
}

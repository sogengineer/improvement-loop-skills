//declscope:core

package engine

import (
	"context"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

const (
	redesignFirst  = "r1/t/s1"
	redesignSecond = "r1/t/s2"
)

func redesignPlan(second string, files ...string) func(shape.Order) shape.Outcome {
	return func(o shape.Order) shape.Outcome {
		out := happy(o)
		if o.Step == domain.StepDesign {
			out.Result.Design.Slices = append(out.Result.Design.Slices[:0], result.SlicePlan{ID: "n1", Files: []string{"c.go"}}, result.SlicePlan{ID: second, Files: files})
		}
		return out
	}
}

func redesignEnd(t *testing.T, e *Engine, f *fakeFiles, entries []domain.Entry, lane string, impl result.Implement, asks ...result.Question) []domain.Entry {
	t.Helper()
	f.outcomes[lane] = shape.Outcome{Lane: lane, Token: 1, Step: domain.StepImplement, Reason: domain.ReplyRecorded, Usage: domain.NewUsage(1, 1, 1), Result: &result.Step{Implement: &impl, Questions: asks}}
	made, err := e.Record(context.Background(), entries, lane, 1, lane)
	if err != nil {
		t.Fatal(err)
	}
	return append(entries, made...)
}

// WHY: A が設計へ戻したとき B が走っている並び。先に設計を始めると、B の申告が届かず、B の変更が古い宣言で入る
func TestTheRedesignWaitsForTheOtherRunningSliceHoweverItEnds(t *testing.T) {
	const lost = "d.go も直す"
	done := result.Implement{Commits: []string{"c2"}, Files: []string{"b.go"}, Merged: true}
	defect := result.Implement{Defect: lost}
	run := domain.NewRun(domain.StepImplement, domain.NewTarget("t", "s2"), 1)
	for name, end := range map[string]func(*Engine, *fakeFiles, []domain.Entry) []domain.Entry{
		"通った": func(e *Engine, f *fakeFiles, rows []domain.Entry) []domain.Entry {
			return redesignEnd(t, e, f, rows, redesignSecond, done)
		},
		"申告した": func(e *Engine, f *fakeFiles, rows []domain.Entry) []domain.Entry {
			return redesignEnd(t, e, f, rows, redesignSecond, defect)
		},
		"人に問うた": func(e *Engine, f *fakeFiles, rows []domain.Entry) []domain.Entry {
			return redesignEnd(t, e, f, rows, redesignSecond, result.Implement{}, result.Question{ID: "q", Title: "問い"})
		},
		"リースが切れた": func(_ *Engine, f *fakeFiles, rows []domain.Entry) []domain.Entry {
			return append(rows, domain.NewReapedEntry(domain.NewStamp(f.now(), 1, redesignSecond, 1), run, domain.LeaseExpired, false))
		},
		"上限で待つ": func(_ *Engine, f *fakeFiles, rows []domain.Entry) []domain.Entry {
			return append(rows, domain.NewDeferredEntry(domain.NewStamp(f.now(), 1, redesignSecond, 1), run, domain.UsageLimit, 9_000_000))
		},
	} {
		f := newFakeFiles()
		e := testEngine(f)
		entries := []domain.Entry{domain.NewLoopStartedEntry(1, "go-2", "d", 1)}
		entries = runTicket(t, e, f, entries, mustTickets(t, e, entries)[0], happy)
		entries = runTicket(t, e, f, entries, mustTickets(t, e, entries)[0], func(o shape.Order) shape.Outcome {
			out := happy(o)
			out.Result.Design.Slices = append(out.Result.Design.Slices, result.SlicePlan{ID: "s2", Files: []string{"b.go"}})
			return out
		})
		for _, tk := range mustTickets(t, e, entries) {
			stamp := domain.NewStamp(f.now(), 1, tk.Lane, 1)
			entries = append(entries, domain.NewIssuedEntry(stamp, tk.Run, stamp.At().Add(domain.Minute)).WithSeat(tk.Model, tk.Seat))
		}
		entries = redesignEnd(t, e, f, entries, redesignFirst, result.Implement{Defect: "c.go も直す"})
		if early := mustTickets(t, e, entries); len(early) != 0 {
			t.Errorf("%s: もう片方が走っているのに券 %+v", name, early)
		}
		entries = end(e, f, entries)
		tickets := mustTickets(t, e, entries)
		if len(tickets) != 1 || tickets[0].Run.Step() != domain.StepDesign {
			t.Errorf("%s: 終わったのに設計の券でない %+v", name, tickets)
			continue
		}
		text := Briefs{}.documents(domain.StepDesign, wrap.BriefInputs{Order: shape.Order{Round: 1, Theme: "t", Lane: "r1/t"}, Entries: entries})
		if !strings.Contains(text, "c.go も直す") || strings.Contains(text, lost) != (name == "申告した") {
			t.Errorf("%s: 設計の依頼文の申告 %q", name, text)
		}
		again := runTicket(t, e, f, entries, tickets[0], redesignPlan("s2", "z.go"))
		want := domain.GatePass
		if name == "通った" {
			want = domain.GateRedo
		}
		if got := again[len(again)-1].Decision(); got != want {
			t.Errorf("%s: s2 の files を替えた設計が %s（期待 %s）", name, got, want)
		}
	}
}

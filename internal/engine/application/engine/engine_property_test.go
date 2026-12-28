//declscope:core

package engine

import (
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/progress"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/step"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

const (
	propertyRuns   = 200
	propertyFaults = 40
)

var faults = []string{"happy", "no_reply", "refused", "usage_limit", "check_fail", "review_high"}

func faulty(kind string) func(shape.Order) shape.Outcome {
	return func(o shape.Order) shape.Outcome {
		out := happy(o)
		switch kind {
		case "no_reply":
			return shape.Outcome{Lane: o.Lane, Token: o.Token, Step: o.Step, Reason: domain.NoReply, Usage: domain.NewMissingUsage("not_reported")}
		case "refused":
			return shape.Outcome{Lane: o.Lane, Token: o.Token, Step: o.Step, Reason: domain.ReplyRefused, Refusal: []string{"欄"}, Usage: domain.NewMissingUsage("x")}
		case "usage_limit":
			return shape.Outcome{Lane: o.Lane, Token: o.Token, Step: o.Step, Reason: domain.UsageLimit, Usage: domain.NewMissingUsage("x")}
		case "check_fail":
			if o.Step == domain.StepCheck {
				out.Result = &result.Step{Check: &result.Check{Tree: "T1", Passed: false, Failures: "G1"}}
				out.Checks[0].Passed = false
			}
		case "review_high":
			if o.Step == domain.StepReview {
				out.Result = &result.Step{Review: &result.Review{Findings: []result.Finding{{ID: "f", Severity: "high", Location: "a.go", Text: "x"}}}}
			}
		}
		return out
	}
}

func TestAnyFaultSequenceEndsClosedOrStoppedWithoutRefusedLines(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		plan := rapid.SliceOfN(rapid.SampledFrom(faults), 0, propertyFaults).Draw(rt, "faults")
		f := newFakeFiles()
		e := testEngine(f)
		entries := []domain.Entry{domain.NewLoopStartedEntry(1, "go-2", "d", 1)}
		ended := false
		for i := 0; i < propertyRuns && !ended; i++ {
			tickets, err := e.Tickets(entries, 0)
			if err != nil {
				rt.Fatal(err)
			}
			rec, _ := domain.FoldRecord(entries)
			seen := map[string]bool{}
			for _, tk := range tickets {
				if seen[tk.Lane] || rec.Lane(tk.Lane).Open() {
					rt.Fatalf("同じレーンか開いたレーンに券: %s", tk.Lane)
				}
				seen[tk.Lane] = true
			}
			if len(tickets) == 0 {
				ended = true
				break
			}
			kind := "happy"
			if i < len(plan) {
				kind = plan[i]
			}
			entries = runTicket(t, e, f, entries, tickets[0], faulty(kind))
			if last := entries[len(entries)-1]; last.Outcome() == domain.Deferred {
				entries = append(entries, domain.NewWokeEntry(domain.NewStamp(f.now(), last.Round(), last.Lane(), 0)))
			}
		}
		if !ended {
			rt.Fatalf("%d 回の実行の後も券が尽きない", propertyRuns)
		}
		for _, en := range entries {
			if en.Kind() == domain.RunEnded && en.Usage() == (domain.Usage{}) {
				rt.Fatalf("トークンも取れない訳も無い: %s", en.Lane())
			}
		}
		p := progress.FoldWith(entries, Readings)
		if p.Round(1).Closed() {
			return
		}
		rec, _ := domain.FoldRecord(entries)
		lanes := func(name string) (bool, bool) {
			l := rec.Lane(name)
			return l.State() == domain.Pending && !l.Open(), l.State() == domain.Escalated
		}
		for _, s := range step.Survey(p, lanes) {
			if s.State() == step.StateStopped {
				return
			}
		}
		rt.Fatalf("周が閉じず、止まったレーンも無いのに券が尽きた（黙った止まり）")
	})
}

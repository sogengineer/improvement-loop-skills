//declscope:core

package wrap

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func TestLedgerPStart01(t *testing.T) {
	t.Log("P-START-01")
	rapid.Check(t, func(rt *rapid.T) {
		var entries []domain.Entry
		r := newRig(nil, nil, nil)
		r.wt.history = []string{"base"}
		r.deps.Entries = func() ([]domain.Entry, error) { return entries, nil }
		var made []string
		run := domain.NewRun(domain.StepImplement, domain.NewTarget("t", ""), 1)
		attempts := int64(rapid.IntRange(3, 12).Draw(rt, "attempts"))
		for token := int64(1); token <= attempts; token++ {
			stamp := domain.NewStamp(domain.Instant(token), 1, "r1/t", token)
			if rapid.Bool().Draw(rt, "back") {
				back, err := domain.NewJudgedEntry(stamp, domain.NewRun(domain.StepCheck, domain.NewTarget("t", ""), 1), domain.GateBack, false, "{}")
				if err != nil {
					rt.Fatal(err)
				}
				entries, made = append(entries, back), nil
				continue
			}
			commits := rapid.IntRange(0, 2).Draw(rt, "commits")
			refused := rapid.Bool().Draw(rt, "refused")
			r.ag.onRun = func() {
				for i := 0; i < commits; i++ {
					c := fmt.Sprintf("c%d-%d", token, i)
					r.wt.history, made = append(r.wt.history, c), append(made, c)
				}
			}
			r.deps.CheckReply = func(domain.StepID, string) (*result.Step, []string) {
				if refused {
					return nil, []string{"implement.handoff.notes は 400 字まで"}
				}
				return &result.Step{Implement: &result.Implement{}}, nil
			}
			o := orderFor(domain.StepImplement)
			o.Token, o.ResultPath = token, fmt.Sprintf("/out/%d", token)
			if err := Run(context.Background(), r.deps, o); err != nil {
				rt.Fatalf("Run: %v", err)
			}
			got := r.out.wrote[o.ResultPath]
			if refused {
				entries = append(entries, domain.NewReapedEntry(stamp, run, domain.ReplyRefused, false))
				continue
			}
			if !slices.Equal(got.Result.Implement.Commits, made) {
				rt.Fatalf("試行 %d が数えたコミット %v（欲しいのは最後の通す・戻すの後の %v）", token, got.Result.Implement.Commits, made)
			}
			decision := map[bool]domain.GateDecision{true: domain.GatePass, false: domain.GateRedo}[len(made) > 0]
			ended, err := domain.NewJudgedEntry(stamp, run, decision, false, "{}")
			if err != nil {
				rt.Fatal(err)
			}
			entries = append(entries, ended)
			if decision == domain.GatePass {
				made = nil
			}
		}
	})
}

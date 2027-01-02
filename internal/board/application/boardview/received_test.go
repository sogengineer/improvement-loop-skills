//declscope:core

package boardview_test

import (
	"slices"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func TestTheFixReceivesTheSameFindingsAsItsBrief(t *testing.T) {
	low := func(location, text string) result.Finding {
		return result.Finding{Severity: "low", Location: location, Text: text}
	}
	review := func(found ...result.Finding) result.Step {
		return result.Step{Review: &result.Review{Findings: found}}
	}
	named := low("c.go:1", "条件の穴")
	named.Criterion = "c"
	r := steerRecord(t).until(3)
	r.run(steeredLane, domain.StepReview, 1, domain.GateBack, review(result.Finding{Severity: "high", Location: "z.go", Text: "前の穴"}, low("a.go:1", "前の書き方")))
	r.run(steeredLane, domain.StepImplement, 1, domain.GatePass, implemented())
	r.run(steeredLane, domain.StepCheck, 1, domain.GatePass, result.Step{})
	r.run(steeredLane, domain.StepReview, 1, domain.GateBack, review(low("a.go:7", "続いた書き方"), low("b.go:1", "1回だけ"), named))
	r.issue(steeredLane, domain.StepImplement)
	handoffs := r.detail(t, steeredLane).Handoffs
	sent, received := handoffs[len(handoffs)-2].Sent, handoffs[len(handoffs)-1].Received
	if got, want := groupOf(received, "fix"), []string{"続いた書き方", "条件の穴"}; !slices.Equal(got, want) {
		t.Errorf("直しが受け取った物 %q（%q のはず）", got, want)
	}
	if got := groupOf(sent, "findings"); !slices.Equal(got, []string{"条件の穴"}) {
		t.Errorf("レビューが渡した中の指摘 %q", got)
	}
}

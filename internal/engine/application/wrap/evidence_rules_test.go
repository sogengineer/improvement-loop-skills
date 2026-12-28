//declscope:core

package wrap

import (
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func TestAcceptTakesMetCriteriaOnlyWithEvidenceThatResolves(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		n := rapid.IntRange(1, 4).Draw(rt, "n")
		r := newRig(nil, nil, nil)
		r.wt.saved = map[string]bool{}
		accept := &result.Accept{}
		missing := false
		for i := 0; i < n; i++ {
			c := result.CriterionVerdict{ID: string(rune('a' + i)), Verdict: rapid.SampledFrom([]string{"met", "unmet", "unverifiable"}).Draw(rt, "verdict"), Evidence: "shots/" + string(rune('a'+i)) + ".png"}
			if rapid.Bool().Draw(rt, "saved") {
				r.wt.saved["/w:"+c.Evidence] = true
			} else if c.Verdict == "met" {
				missing = true
			}
			accept.Criteria = append(accept.Criteria, c)
		}
		r.deps.CheckReply = func(domain.StepID, string) (*result.Step, []string) { return &result.Step{Accept: accept}, nil }
		got := mustRun(t, r, orderFor(domain.StepAccept))
		if refused := got.Reason == domain.ReplyRefused; refused != missing || refused != (len(got.Refusal) > 0) {
			rt.Fatalf("引けない証拠 %v・終了理由 %s・断りの文 %v", missing, got.Reason, got.Refusal)
		}
	})
}

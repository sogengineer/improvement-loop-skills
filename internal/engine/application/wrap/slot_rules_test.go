//declscope:core

package wrap

import (
	"slices"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func TestTheSlotIsFreedAfterTheChecksAndBeforeTheAgentOrTheCI(t *testing.T) {
	for _, c := range []struct {
		step domain.StepID
		want []string
	}{
		{domain.StepIntake, []string{"検査", "空ける", "エージェント"}},
		{domain.StepPublish, []string{"検査", "公開", "空ける", "CI"}},
	} {
		var seen []string
		saw := func(what string) func() { return func() { seen = append(seen, what) } }
		r := newRig(checkedOn("tree0"), &result.Step{Intake: &result.Intake{}}, nil)
		r.deps.Baseline, r.deps.PrePublish = base, prePR
		r.chk.onRun, r.ag.onRun, r.pub.onPublish, r.pub.onCI = saw("検査"), saw("エージェント"), saw("公開"), saw("CI")
		r.deps.FreeSlot = saw("空ける")
		mustRun(t, r, orderFor(c.step))
		if len(seen) < len(c.want) || !slices.Equal(seen[:len(c.want)], c.want) {
			t.Fatalf("%s の順が違う: %v（期待 %v）", c.step, seen, c.want)
		}
	}
}

//declscope:namespace judge

package step_test

import (
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/progress"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/step"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func TestCitationMissesAloneNeverEndTheThemeAndAnyPurposeMissDoes(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		misses := rapid.SliceOfN(rapid.SampledFrom([]string{"citation", "purpose"}), 0, 5).Draw(rt, "misses")
		human := rapid.Bool().Draw(rt, "human")
		purpose := false
		for _, m := range misses {
			purpose = purpose || m == "purpose"
		}
		facts := step.NewDesignFacts(misses, 0, []progress.Slice{progress.NewSlice("a", nil, []string{"x"})}, false)
		got := step.Judge(judgeRun(domain.StepDesign, ""), judgeProgress(judgeEntries(), human), facts)
		var want domain.GateDecision
		switch {
		case purpose && human:
			want = domain.GateAsk
		case purpose:
			want = domain.GateAbandon
		case len(misses) > 0:
			want = domain.GateRedo
		default:
			want = domain.GatePass
		}
		if got.Decision() != want || got.Closes() != (want == domain.GateAbandon) {
			rt.Fatalf("外れ %v・人の要求 %v: %s（閉じる %v）。期待 %s", misses, human, got.Decision(), got.Closes(), want)
		}
		if got.Decision() != domain.GatePass && got.Why() == "" {
			rt.Fatalf("通さないのに訳が無い")
		}
	})
}

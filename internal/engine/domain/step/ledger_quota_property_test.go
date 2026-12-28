//declscope:core

package step_test

import (
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/progress"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/step"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func TestLedgerPQuota01(t *testing.T) {
	t.Log("P-QUOTA-01")
	intake := domain.NewRun(domain.StepIntake, domain.NewTarget("", ""), 1)
	rapid.Check(t, func(r *rapid.T) {
		quota := rapid.IntRange(0, 4).Draw(r, "quota")
		names := rapid.SliceOfN(rapid.SampledFrom([]string{"a", "b", "c", "d", "e", "f"}), 1, 12).Draw(r, "themes")
		themes := map[string]bool{}
		requests := make([]step.Request, 0, len(names))
		for _, name := range names {
			themes[name] = true
			requests = append(requests, step.NewRequest("adopt", name, ""))
		}
		got := step.Judge(intake, progress.FoldWith(nil, nil), step.NewIntakeFacts(requests, quota)).Decision()
		want := domain.GatePass
		if quota > 0 && len(themes) > quota {
			want = domain.GateRedo
		}
		if got != want {
			r.Fatalf("採用枠 %d・要求 %d 件・テーマ %d 個で %s（欲しいのは %s）", quota, len(requests), len(themes), got, want)
		}
	})
}

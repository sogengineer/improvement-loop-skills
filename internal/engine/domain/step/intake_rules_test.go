//declscope:core

package step_test

import (
	"slices"
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/step"
)

func TestIntakeWorkAlwaysAsksForCandidatesWhileTheInboxIsShort(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		market, growth := rapid.Bool().Draw(r, "market"), rapid.Bool().Draw(r, "growth")
		requests, quota := rapid.IntRange(0, 10).Draw(r, "requests"), rapid.IntRange(0, 10).Draw(r, "quota")
		work := step.IntakeWork(market, growth, requests, quota)
		if quota > 0 && requests >= quota {
			if len(work) != 0 {
				r.Fatalf("人の要求 %d 件が採用枠 %d を満たすのに %v", requests, quota, work)
			}
			return
		}
		if len(work) == 0 || work[0] != "候補の洗い出し" {
			r.Fatalf("採用枠 %d に人の要求 %d 件で、候補の洗い出しが無い: %v", quota, requests, work)
		}
		if slices.Contains(work, "市場の調べ") != market || slices.Contains(work, "成長施策の要求票") != growth {
			r.Fatalf("市場 %v・成長施策 %v の設定と違う: %v", market, growth, work)
		}
	})
}

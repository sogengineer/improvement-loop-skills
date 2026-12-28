//declscope:namespace judge

package step_test

import (
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/step"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func TestLedgerPStart02(t *testing.T) {
	t.Log("P-START-02")
	rapid.Check(t, func(r *rapid.T) {
		entries := judgeEntries()
		from := rapid.SampledFrom([]domain.StepID{"", domain.StepCheck, domain.StepReview, domain.StepAccept, domain.StepPublish}).Draw(r, "back")
		if from != "" {
			entries = append(entries, judgeEnded("r1/t", judgeRun(from, ""), domain.GateBack))
		}
		commits := rapid.IntRange(0, 2).Draw(r, "commits")
		got := step.Judge(judgeRun(domain.StepImplement, ""), judgeProgress(entries, false), step.NewImplementFacts(commits, nil, true, 0, false)).Decision()
		want := domain.GatePass
		if commits == 0 && from == "" {
			want = domain.GateRedo
		}
		if got != want {
			r.Fatalf("%q で戻された後の実装・コミット %d 件で %s（欲しいのは %s）", from, commits, got, want)
		}
	})
}

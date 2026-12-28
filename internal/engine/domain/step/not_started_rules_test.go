package step_test

import (
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/progress"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/step"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func TestAQuestionBeforeTheStepStartsCostsNoTryAndApprovesNoSchemaChange(t *testing.T) {
	const lane = "r1/t"
	run := domain.NewRun(domain.StepDesign, domain.NewTarget("t", ""), 1)
	rapid.Check(t, func(rt *rapid.T) {
		entries := []domain.Entry{domain.NewLoopStartedEntry(1, "test", "digest", 1)}
		agentAsked := 0
		for i, n := 1, rapid.IntRange(1, 8).Draw(rt, "n"); i <= n; i++ {
			stamp := domain.NewStamp(domain.Instant(i), 1, lane, int64(i))
			asked, err := domain.NewJudgedEntry(stamp, run, domain.GateAsk, false, "{}")
			if err != nil {
				rt.Fatal(err)
			}
			if rapid.Bool().Draw(rt, "byAgent") {
				agentAsked++
			} else {
				asked = asked.WithUsage(domain.NewMissingUsage(domain.NotStartedUsage))
			}
			entries = append(entries, domain.NewIssuedEntry(stamp, run, 1<<40), asked, domain.NewAnsweredEntry(domain.NewStamp(domain.Instant(i), 1, lane, 0), `{"choice":"retry"}`))
		}
		rec, refused := domain.FoldRecord(entries)
		if l := rec.Lane(lane); len(refused) != 0 || l.State() != domain.Pending || l.Total() != agentAsked || rec.ThemeUse(lane).Tries() != agentAsked {
			rt.Fatalf("始める前の問いを試行に数えた: レーン %d・テーマ %d（期待 %d）・断られた行 %v", l.Total(), rec.ThemeUse(lane).Tries(), agentAsked, refused)
		}
		design := step.NewDesignFacts(nil, 0, []progress.Slice{progress.NewSlice("s1", nil, []string{"a.go"})}, true)
		passed := step.Judge(run, progress.FoldWith(entries, nil), design).Decision() == domain.GatePass
		if passed != (agentAsked > 0) {
			rt.Fatalf("DB の形を変える設計が通った=%v（エージェントの問いへの答え %d 回）", passed, agentAsked)
		}
	})
}

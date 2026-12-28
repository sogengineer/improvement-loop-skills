package metrics_test

import (
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/metrics"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/progress"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func metricsRun(lane string, id domain.StepID, theme string, at domain.Instant, d domain.GateDecision) []domain.Entry {
	r := domain.NewRun(id, domain.NewTarget(theme, ""), 1)
	e, err := domain.NewJudgedEntry(domain.NewStamp(at+10, 1, lane, int64(at)), r, d, false, "{}")
	if err != nil {
		panic(err)
	}
	return []domain.Entry{
		domain.NewIssuedEntry(domain.NewStamp(at, 1, lane, int64(at)), r, at+100),
		e.WithSeat("m", "").WithUsage(domain.NewUsage(1, 2, 3)),
	}
}

func TestCountRoundFigures(t *testing.T) {
	entries := make([]domain.Entry, 0, 16)
	entries = append(entries, metricsRun("r1", domain.StepIntake, "", 100, domain.GatePass)...)
	entries = append(entries, metricsRun("r1/a", domain.StepPublish, "a", 200, domain.GatePass)...)
	entries = append(entries, metricsRun("r1/b", domain.StepDesign, "b", 300, domain.GateAsk)...)
	entries = append(entries, domain.NewAnsweredEntry(domain.NewStamp(350, 1, "r1/b", 0), "{}"))
	entries = append(entries, metricsRun("r1/b", domain.StepPublish, "b", 400, domain.GateBack)...)
	entries = append(entries, metricsRun("r1/b", domain.StepPublish, "b", 500, domain.GatePass)...)
	entries = append(entries, domain.NewCheckRanEntry(domain.NewStamp(510, 1, "r1/b", 500), "go", "w", true, 7, "設定が変わった"))
	entries = append(entries, metricsRun("r2", domain.StepIntake, "", 600, domain.GatePass)...)
	entries = append(entries, domain.NewReapedEntry(domain.NewStamp(700, 1, "r1/b", 9), domain.NewRun(domain.StepCheck, domain.NewTarget("b", ""), 1),
		domain.NoReply, false))
	p := progress.FoldWith(entries, func(e domain.Entry) progress.Reading {
		return progress.NewIntakeReading([]progress.Adopted{progress.NewAdopted("a", "human"), progress.NewAdopted("b", "ai")})
	})
	f := metrics.Count(entries, p, 1)
	checks := map[string][2]int64{
		"採った":         {int64(f.Adopted()), 2},
		"触らずに PR":     {int64(f.Untouched()), 1},
		"答えて PR":      {int64(f.AnsweredToPR()), 1},
		"問い":          {int64(f.Asks()), 1},
		"答え":          {int64(f.Answers()), 1},
		"PR":          {int64(f.PRs()), 2},
		"取り込み":        {int64(f.TakeIns()), 3},
		"衝突の取り込み":     {int64(f.ConflictTakeIns()), 1},
		"起こし直し":       {int64(f.Restarts()), 1},
		"記録の欠け":       {int64(f.Gaps()), 1},
		"答え待ちの時間":     {int64(f.AnswerWait()), 40},
		"重い検査の時間":     {int64(f.HeavyCheckTime()), 7},
		"PR までの中央値":   {int64(f.MedianToPR()), 250},
		"モデル m のトークン": {f.Tokens("m"), 6 * 5},
	}
	for name, c := range checks {
		if c[0] != c[1] {
			t.Errorf("%s: %d。want %d", name, c[0], c[1])
		}
	}
}

func TestTimeToPRStartsWhenTheThemeWasAdopted(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		adopted := domain.Instant(rapid.IntRange(1, 1000).Draw(rt, "adopted"))
		first := adopted + domain.Instant(rapid.IntRange(1, 1000).Draw(rt, "idle"))
		entries := metricsRun("r1", domain.StepIntake, "", adopted-10, domain.GatePass)
		entries = append(entries, metricsRun("r1/a", domain.StepPublish, "a", first, domain.GatePass)...)
		p := progress.FoldWith(entries, func(domain.Entry) progress.Reading {
			return progress.NewIntakeReading([]progress.Adopted{progress.NewAdopted("a", "human")})
		})
		if got, want := metrics.Count(entries, p, 1).MedianToPR(), domain.Span(first+10-adopted); got != want {
			rt.Fatalf("PR までの時間 %d（採ってから %d）", got, want)
		}
	})
}

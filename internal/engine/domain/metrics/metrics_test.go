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

func TestTheGapsNameOnlyTheRunsWhoseUsageIsUnknown(t *testing.T) {
	entries := make([]domain.Entry, 0, 5)
	for i, why := range []string{"engine_step", "not_started", "not_reported", "", "エージェントを起こしていない"} {
		e, err := domain.NewJudgedEntry(domain.NewStamp(domain.Instant(i+1), 1, "r1/a", int64(i+1)), domain.NewRun(domain.StepReview, domain.NewTarget("a", ""), 1), domain.GatePass, false, "{}")
		if err != nil {
			t.Fatal(err)
		}
		entries = append(entries, e.WithUsage(domain.NewMissingUsage(why)))
	}
	f := metrics.Count(entries, progress.FoldWith(entries, nil), 1)
	if steps := f.UnmeasuredSteps(); f.Gaps() != 5 || len(steps) != 1 || steps[0] != domain.StepReview || f.Unmeasured(domain.StepReview) != 3 {
		t.Errorf("欠け %d・量の分からない実行 %v %d", f.Gaps(), steps, f.Unmeasured(domain.StepReview))
	}
}

func TestACheckIsAFlakySuspectOnlyWhenItPassesAfterFailingOnTheSameTree(t *testing.T) {
	type ran struct {
		check, tree string
		passed      bool
	}
	for _, c := range []struct {
		name string
		rows []ran
		want int
	}{
		{"同じ木で落ちて通った", []ran{{"go", "T", false}, {"go", "T", true}}, 1},
		{"2度落ちて通った", []ran{{"go", "T", false}, {"go", "T", false}, {"go", "T", true}, {"go", "T", true}}, 1},
		{"直した木で通った", []ran{{"go", "T", false}, {"go", "U", true}}, 0},
		{"別の検査が通った", []ran{{"go", "T", false}, {"lint", "T", true}}, 0},
		{"通っただけ", []ran{{"go", "T", true}, {"go", "T", true}}, 0},
		{"通ってから落ちた", []ran{{"go", "T", true}, {"go", "T", false}}, 0},
	} {
		entries := make([]domain.Entry, 0, len(c.rows))
		for i, r := range c.rows {
			entries = append(entries, domain.NewCheckRanEntry(domain.NewStamp(domain.Instant(i+1), 1, "r1/a", int64(i+1)), r.check, r.tree, r.passed, 1, ""))
		}
		if got := metrics.Count(entries, progress.FoldWith(entries, nil), 1).FlakySuspects(); got != c.want {
			t.Errorf("%s: %d 件（期待 %d）", c.name, got, c.want)
		}
	}
}

// WHY: 使い回した合格は回していないので時間が0。数えると、落ちたままの検査が通ったように見える
func TestAReusedPassIsNotAFlakySuspectAndDoesNotHideTheNextRealOne(t *testing.T) {
	row := func(at domain.Instant, passed bool, took domain.Span) domain.Entry {
		return domain.NewCheckRanEntry(domain.NewStamp(at, 1, "r1/a", int64(at)), "go", "T", passed, took, "")
	}
	entries := []domain.Entry{row(1, true, 5), row(2, false, 5), row(3, true, 0), row(4, true, 5)}
	for upto, want := range map[int]int{3: 0, 4: 1} {
		if got := metrics.Count(entries[:upto], progress.FoldWith(entries[:upto], nil), 1).FlakySuspects(); got != want {
			t.Errorf("%d 行目まで: %d 件（期待 %d）", upto, got, want)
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

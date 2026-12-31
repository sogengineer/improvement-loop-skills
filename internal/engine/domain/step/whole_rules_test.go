package step_test

import (
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/step"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func TestARulesViolationRedoesTheSameSliceUnlessAskedOrReported(t *testing.T) {
	const excerpt = "a.go:3: 行が長い"
	impl := judgeRun(domain.StepImplement, "a")
	facts := func(defect bool) step.Facts {
		return step.NewImplementFacts(1, []string{"x"}, false, 0, defect).WithViolation(excerpt)
	}
	back, err := domain.NewJudgedEntry(domain.NewStamp(1, 1, "r1/t/a", 1), impl, domain.GateBack, false, "{}")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name    string
		facts   step.Facts
		entries []domain.Entry
		want    domain.GateDecision
		why     string
	}{
		{"違反", facts(false), nil, domain.GateRedo, excerpt},
		{"問い", facts(false).WithQuestions(1), nil, domain.GateAsk, ""},
		{"1回目の申告", facts(true), nil, domain.GateBack, ""},
		{"2回目の申告", facts(true), []domain.Entry{back}, domain.GateRedo, "1回まで"},
		{"違反なし", step.NewImplementFacts(1, []string{"x"}, true, 0, false).WithViolation(""), nil, domain.GatePass, ""},
	} {
		got := step.Judge(impl, judgeProgress(append(judgeEntries(), c.entries...), false), c.facts)
		if got.Decision() != c.want || !strings.Contains(string(got.Why()), c.why) {
			t.Errorf("%s: %s %q", c.name, got.Decision(), got.Why())
		}
	}
}

func TestOnlyTheFirstDefectOfAThemeIsAccepted(t *testing.T) {
	if !step.AcceptsDefect(0) || step.AcceptsDefect(1) {
		t.Fatal("設計への差し戻しは1テーマに1回")
	}
}

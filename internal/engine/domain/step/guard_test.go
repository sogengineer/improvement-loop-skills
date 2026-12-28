package step_test

import (
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/progress"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/step"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func TestAnImplementWithARefusedGuardIsRedoneWithTheReasons(t *testing.T) {
	p := progress.FoldWith([]domain.Entry{domain.NewLoopStartedEntry(1, "test", "digest", 1)}, nil)
	run := domain.NewRun(domain.StepImplement, domain.NewTarget("t", ""), 1)
	facts := step.NewImplementFacts(1, []string{"x"}, true, 0, false)
	if v := step.Judge(run, p, facts); v.Decision() != domain.GatePass {
		t.Fatalf("ガードの訳が無いのに %s", v.Decision())
	}
	v := step.Judge(run, p, facts.WithGuardRefused([]string{"f1: 直す前の中身でも通る", "f3: 直しを守る試験（guard）が無い"}))
	if v.Decision() != domain.GateRedo || !strings.Contains(v.Why(), "\nf1: 直す前の中身でも通る\nf3: ") {
		t.Fatalf("ガードを受けなかった実装 %s %q", v.Decision(), v.Why())
	}
}

//declscope:core

package wrap

import (
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

const (
	prePR = "pre-pr-check-command"
	base  = "baseline-check"
)

func TestPrePublishCheckGatesThePush(t *testing.T) {
	r := newRig(checkedOn("tree0"), nil, nil)
	r.deps.PrePublish = prePR
	r.chk.failing = map[string]bool{prePR: true}
	got := mustRun(t, r, orderFor(domain.StepPublish))
	if r.pub.pushes != 0 || !strings.HasPrefix(got.Result.Publish.Refused, PrePublishRefusal) || got.Result.Publish.Tree != "tree0" {
		t.Fatalf("落ちたのに押し上げた %+v pushes=%d", got.Result.Publish, r.pub.pushes)
	}
	if len(got.Checks) != 1 || got.Checks[0].Check != prePR || got.Checks[0].Passed {
		t.Fatalf("組の結果 %+v", got.Checks)
	}
	r.chk.failing = nil
	got = mustRun(t, r, orderFor(domain.StepPublish))
	if r.pub.pushes != 1 || got.Result.Publish.Refused != "" || !got.Checks[0].Passed {
		t.Fatalf("通ったのに押し上げない %+v", got)
	}
}

func TestPrePublishCheckIsReusedOnTheSameTreeAndSkippedWhenUnset(t *testing.T) {
	r := newRig(append(checkedOn("tree0"), checkRan(prePR, "tree0", true)), nil, nil)
	r.deps.PrePublish = prePR
	got := mustRun(t, r, orderFor(domain.StepPublish))
	if len(r.chk.ran) != 0 || !got.Checks[0].Reused || r.pub.pushes != 1 {
		t.Fatalf("使い回さない %+v ran=%v", got.Checks, r.chk.ran)
	}
	r = newRig(checkedOn("tree0"), nil, nil)
	got = mustRun(t, r, orderFor(domain.StepPublish))
	if len(r.chk.ran) != 0 || len(got.Checks) != 0 || r.pub.pushes != 1 {
		t.Fatalf("設定に無いのに回した %v", r.chk.ran)
	}
}

func TestBaselineFailureAsksBeforeTheAgent(t *testing.T) {
	r := newRig(nil, &result.Step{Intake: &result.Intake{}}, nil)
	r.deps.Baseline = base
	r.chk.failing = map[string]bool{base: true}
	got := mustRun(t, r, orderFor(domain.StepIntake))
	if r.ag.calls != 0 || got.Result == nil || len(got.Result.Questions) != 1 || got.Result.Questions[0].ID != BaselineQuestion {
		t.Fatalf("落ちたのにエージェントを起こした %+v calls=%d", got.Result, r.ag.calls)
	}
	if got.Checks[0].Check != base || got.Checks[0].Tree != "rev-main^{tree}" || got.Usage.Missing() == "" {
		t.Fatalf("組の結果 %+v %+v", got.Checks, got.Usage)
	}
	r.chk.failing = nil
	if mustRun(t, r, orderFor(domain.StepIntake)); r.ag.calls != 1 {
		t.Fatal("通ったのにエージェントを起こさない")
	}
	fix := newRig(nil, &result.Step{Implement: &result.Implement{}}, nil)
	fix.deps.Baseline = base
	mustRun(t, fix, orderFor(domain.StepImplement))
	slice := orderFor(domain.StepImplement)
	slice.Slice = "s1"
	mustRun(t, fix, slice)
	if len(fix.chk.ran) != 1 {
		t.Fatalf("直しの実装の前に回したか、スライスの実装の前に回さない %v", fix.chk.ran)
	}
}

func TestBaselineSkipAnswerHoldsUntilTheStepPasses(t *testing.T) {
	answer := domain.NewAnsweredEntry(domain.NewStamp(1, 1, "r1/t", 0), `{"question":"baseline","choice":"skip"}`)
	r := newRig([]domain.Entry{answer}, &result.Step{Intake: &result.Intake{}}, nil)
	r.deps.Baseline = base
	r.chk.failing = map[string]bool{base: true}
	if mustRun(t, r, orderFor(domain.StepIntake)); len(r.chk.ran) != 0 || r.ag.calls != 1 {
		t.Fatalf("飛ばすと答えたのに回した %v", r.chk.ran)
	}
	passed, err := domain.NewJudgedEntry(domain.NewStamp(2, 1, "r1/t", 5), domain.NewRun(domain.StepIntake, domain.NewTarget("", ""), 1), domain.GatePass, false, "{}")
	if err != nil {
		t.Fatal(err)
	}
	r = newRig([]domain.Entry{answer, passed}, &result.Step{Intake: &result.Intake{}}, nil)
	r.deps.Baseline = base
	r.chk.failing = map[string]bool{base: true}
	if mustRun(t, r, orderFor(domain.StepIntake)); r.ag.calls != 0 {
		t.Fatal("通った後のステップで、前の答えで飛ばした")
	}
}

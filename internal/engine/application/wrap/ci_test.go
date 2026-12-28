//declscope:core

package wrap

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func ciRunning() shape.CIState {
	return shape.CIState{Checks: []shape.CICheck{{Name: "check"}}, Runs: []shape.CIRun{{ID: 9, Name: "ci", Attempt: 1}}}
}

func ciEnded(failed bool, attempt int) shape.CIState {
	return shape.CIState{Checks: []shape.CICheck{{Name: "build", Done: true}, {Name: "check", Done: true, Failed: failed, Job: 5}},
		Runs: []shape.CIRun{{ID: 9, Name: "ci", Done: true, Failed: failed, Attempt: attempt}}}
}

func published(t *testing.T, r *rig) *result.Publish {
	t.Helper()
	o := orderFor(domain.StepPublish)
	if err := Run(context.Background(), r.deps, o); err != nil {
		t.Fatal(err)
	}
	return r.out.wrote[o.ResultPath].Result.Publish
}

func ciRig(more []domain.Entry, states ...shape.CIState) *rig {
	r := newRig(append(checkedEntries("tree0"), more...), nil, nil)
	r.pub.ci = states
	return r
}

func checkedEntries(tree string) []domain.Entry {
	stamp := domain.NewStamp(1, 1, "r1/t", 2)
	passed, err := domain.NewJudgedEntry(stamp, domain.NewRun(domain.StepCheck, domain.NewTarget("t", ""), 1), domain.GatePass, false, "{}")
	if err != nil {
		panic(err)
	}
	return []domain.Entry{domain.NewCheckRanEntry(stamp, "G1", tree, true, 1, ""), passed}
}

func TestPublishWaitsForTheCIOfThePushedHeadAndReportsItsFailure(t *testing.T) {
	r := ciRig(nil, ciRunning(), ciRunning(), ciEnded(true, 1))
	r.pub.log = "FAIL a.test.ts > 読み直す"
	p := published(t, r)
	if !strings.HasPrefix(p.Refused, CIRefusal+"check\n") || !strings.Contains(p.Refused, "読み直す") || p.Number != 7 || p.State != "draft" {
		t.Fatalf("%+v", p)
	}
	if len(r.pub.asked) != 3 || r.pub.asked[0] != "head0" || r.waited != 2 {
		t.Fatalf("聞いた先頭 %v・待ち %d", r.pub.asked, r.waited)
	}
}

func TestAPullMergedWhileWaitingIsReportedAsMerged(t *testing.T) {
	r := ciRig(nil, ciRunning(), ciEnded(true, 1))
	r.deps.Wait = func(context.Context, domain.Span) error {
		r.pub.state = "merged"
		return nil
	}
	if p := published(t, r); p.State != "merged" || !strings.HasPrefix(p.Refused, CIRefusal) {
		t.Fatalf("%+v", p)
	}
}

func TestAPullMergedBeforeThePushIsNotReplacedByASecondPull(t *testing.T) {
	r := ciRig(nil)
	r.pub.number, r.pub.state = 7, "draft"
	r.pub.onPublish = func() { r.pub.state = "merged" }
	if p := published(t, r); r.pub.creates != 0 || p.State != "merged" || p.Number != 7 {
		t.Fatalf("作った PR %d 本・%+v", r.pub.creates, p)
	}
}

func TestAConflictedPublishStillRecordsThePullState(t *testing.T) {
	r := ciRig(nil)
	r.pub.number, r.pub.state = 7, "open"
	r.wt.conflicts = map[string][]string{"/w<-main": {"a.go"}}
	if p := published(t, r); p.State != "open" || !strings.HasPrefix(p.Refused, ConflictRefusal) {
		t.Fatalf("%+v", p)
	}
}

func TestPublishPassesWhenEveryCheckOfTheHeadPassed(t *testing.T) {
	r := ciRig(nil, ciRunning(), ciEnded(false, 1))
	if p := published(t, r); p.Refused != "" || p.State != "draft" || r.now != domain.Instant(2*domain.Minute) {
		t.Fatalf("%+v・待ち %d", p, r.waited)
	}
}

// WHY: 合格が1つ見えただけで閉じると、2分のうちに遅れて出る落ちを見逃す
func TestAFailureAppearingAfterAPassedRunSendsTheFixBack(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		early := rapid.IntRange(1, int(2*domain.Minute/(domain.Minute/2))).Draw(rt, "early")
		late := ciEnded(false, 1)
		late.Checks = append(late.Checks, shape.CICheck{Name: "late", Done: true, Failed: true})
		var states []shape.CIState
		for len(states) < early {
			states = append(states, ciEnded(false, 1))
		}
		r := ciRig(nil, append(states, late)...)
		if p := published(t, r); !strings.HasPrefix(p.Refused, CIRefusal+"late") {
			rt.Fatalf("合格を %d 回見た後の落ちを見逃した %+v", early, p)
		}
	})
}

func TestARepositoryWithoutCIClosesAfterTwoMinutes(t *testing.T) {
	r := ciRig(nil, shape.CIState{})
	if p := published(t, r); p.Refused != "" || r.now != domain.Instant(2*domain.Minute) {
		t.Fatalf("%+v・%d", p, r.now)
	}
}

func TestCIThatNeverEndsIsReportedAfterFortyMinutes(t *testing.T) {
	r := ciRig(nil, ciRunning())
	if p := published(t, r); !strings.HasPrefix(p.Refused, ciUnfinished) || r.now != domain.Instant(40*domain.Minute) {
		t.Fatalf("%+v・%d", p, r.now)
	}
}

func TestOnlyAnExternalStatusIsNotEnoughBeforeTwoMinutes(t *testing.T) {
	external := shape.CIState{Checks: []shape.CICheck{{Name: "preview", Done: true}}}
	r := ciRig(nil, external)
	if p := published(t, r); p.Refused != "" || r.now != domain.Instant(2*domain.Minute) {
		t.Fatalf("%+v・%d", p, r.now)
	}
	late := ciRig(nil, external, ciEnded(true, 1))
	if p := published(t, late); !strings.HasPrefix(p.Refused, CIRefusal) {
		t.Fatalf("後から出た落ちを見逃した %+v", p)
	}
}

func TestAFailedReadOfCIIsRetriedUntilTheLimit(t *testing.T) {
	r := ciRig(nil)
	r.pub.ciErrors = 3
	if p := published(t, r); p.Refused != "" || r.waited != 4 {
		t.Fatalf("%+v・待ち %d", p, r.waited)
	}
	down := ciRig(nil)
	down.pub.ciErrors = 1000
	if err := Run(context.Background(), down.deps, orderFor(domain.StepPublish)); err == nil || down.now != domain.Instant(40*domain.Minute) {
		t.Fatalf("%v・%d", err, down.now)
	}
}

func refusedByCI(t *testing.T, head string) []domain.Entry {
	t.Helper()
	raw, err := json.Marshal(result.Step{Publish: &result.Publish{Head: head, Refused: CIRefusal + "check"}})
	if err != nil {
		t.Fatal(err)
	}
	back, err := domain.NewJudgedEntry(domain.NewStamp(2, 1, "r1/t", 3), domain.NewRun(domain.StepPublish, domain.NewTarget("t", ""), 1), domain.GateBack, false, string(raw))
	if err != nil {
		t.Fatal(err)
	}
	return []domain.Entry{back}
}

func TestCIThatFailedOnTheSameHeadIsRerunOnce(t *testing.T) {
	r := ciRig(refusedByCI(t, "head0"), ciEnded(true, 1), ciEnded(true, 1), ciRunning(), ciEnded(false, 2))
	if p := published(t, r); p.Refused != "" || !slices.Equal(r.pub.reruns, []int64{9}) {
		t.Fatalf("%+v・回し直し %v", p, r.pub.reruns)
	}
}

func TestARerunAlreadyAskedIsNotAskedAgain(t *testing.T) {
	r := ciRig(refusedByCI(t, "head0"), ciEnded(true, 2))
	if p := published(t, r); !strings.HasPrefix(p.Refused, CIRefusal) || len(r.pub.reruns) != 0 {
		t.Fatalf("%+v・回し直し %v", p, r.pub.reruns)
	}
}

func TestCIThatFailedWithoutAnEarlierRefusalOfThisHeadIsNotRerun(t *testing.T) {
	for _, before := range [][]domain.Entry{nil, refusedByCI(t, "older")} {
		r := ciRig(before, ciEnded(true, 1))
		if p := published(t, r); !strings.HasPrefix(p.Refused, CIRefusal) || len(r.pub.reruns) != 0 {
			t.Fatalf("%+v・回し直し %v", p, r.pub.reruns)
		}
	}
}

func TestACancelledPublishStopsWaitingForCI(t *testing.T) {
	r := ciRig(nil, ciRunning())
	ctx, cancel := context.WithCancel(context.Background())
	r.deps.Wait = func(ctx context.Context, _ domain.Span) error { cancel(); return ctx.Err() }
	if err := Run(ctx, r.deps, orderFor(domain.StepPublish)); err == nil {
		t.Fatal("取り消されても終わった扱いになった")
	}
}

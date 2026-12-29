//declscope:core

package wrap

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"pgregory.net/rapid"
)

func guardEnd(t testing.TB, token int64, id domain.StepID, d domain.GateDecision, r result.Step) domain.Entry {
	raw, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	e, err := domain.NewJudgedEntry(domain.NewStamp(domain.Instant(token), 1, "r1/t", token), domain.NewRun(id, domain.NewTarget("t", ""), 1), d, false, string(raw))
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func highReview(t testing.TB, token int64) domain.Entry {
	return guardEnd(t, token, domain.StepReview, domain.GateBack, result.Step{Review: &result.Review{Findings: []result.Finding{
		{ID: "f1", Severity: "high", Location: "a.go", Evidence: "e", Text: "壊れる"}, {ID: "f2", Severity: "medium", Location: "b.go", Evidence: "e", Text: "遅い"}}}})
}

func honestGuard(commit, _ string, _ result.Guard, _ int) (bool, error) {
	return commit == "head0", nil
}

func guardRig(t testing.TB, guarded bool, replies []result.FindingReply, entries ...domain.Entry) *rig {
	r := newRig(append([]domain.Entry{highReview(t, 1)}, entries...), &result.Step{Implement: &result.Implement{Replies: replies}}, nil)
	r.wt.commits = []string{"c1"}
	r.deps.Guarded = guarded
	r.chk.guard = honestGuard
	return r
}

var fixedWithGuard = result.FindingReply{Finding: "f1", Action: "fixed", Evidence: "a.go", Guard: &result.Guard{File: "a_test.go", Name: "TestA"}}

func TestAHighFixCountsOnlyWithAGuardThatFailsBeforeAndPassesAfter(t *testing.T) {
	flaky := func(commit, _ string, _ result.Guard, n int) (bool, error) { return commit == "head0" && n%2 == 1, nil }
	before := func(string, string, result.Guard, int) (bool, error) { return true, nil }
	broken := func(string, string, result.Guard, int) (bool, error) {
		return false, errors.New("試験の名 TestA がファイルに無い")
	}
	cases := map[string]struct {
		replies []result.FindingReply
		guard   func(string, string, result.Guard, int) (bool, error)
		want    string
	}{
		"受ける":    {[]result.FindingReply{fixedWithGuard}, honestGuard, ""},
		"退けた":    {[]result.FindingReply{{Finding: "f1", Action: "rebutted", Evidence: "a.go:3"}}, honestGuard, ""},
		"ガードが無い": {[]result.FindingReply{{Finding: "f1", Action: "fixed", Evidence: "a.go"}}, honestGuard, "f1: 直しを守る試験"},
		"返答が無い":  {[]result.FindingReply{{Finding: "f2", Action: "fixed", Evidence: "b.go"}}, honestGuard, "f1: 直したか退けたか"},
		"揺れる":    {[]result.FindingReply{fixedWithGuard}, flaky, "f1: 直した後の中身で、同じ試験の結果が回すたびに違う"},
		"前で通る":   {[]result.FindingReply{fixedWithGuard}, before, "f1: 直す前の中身でも通る"},
		"回せない":   {[]result.FindingReply{fixedWithGuard}, broken, "f1: 直した後の中身で回せない"},
	}
	for name, c := range cases {
		r := guardRig(t, true, c.replies)
		r.chk.guard = c.guard
		got := mustRun(t, r, orderFor(domain.StepImplement)).Result.Implement.GuardRefused
		if c.want == "" && len(got) != 0 || c.want != "" && (len(got) != 1 || !strings.HasPrefix(got[0], c.want)) {
			t.Errorf("%s: 受けなかった理由 %q（欲しいのは %q で始まる1行）", name, got, c.want)
		}
	}
}

func TestTheTreeBeforeTheFixIsWhereTheFixFirstStarted(t *testing.T) {
	earlier := guardEnd(t, 2, domain.StepImplement, domain.GateRedo, result.Step{Implement: &result.Implement{Commits: []string{"c0"}}})
	r := guardRig(t, true, []result.FindingReply{fixedWithGuard}, earlier)
	r.wt.history, r.wt.starts = []string{"s0", "c0", "head0"}, map[string]string{startName([]domain.Entry{highReview(t, 1)}, "r1/t"): "s0"}
	r.chk.guard = func(commit, _ string, _ result.Guard, _ int) (bool, error) { return commit != "rev-c0^", nil }
	if got := mustRun(t, r, orderFor(domain.StepImplement)).Result.Implement.GuardRefused; len(got) != 0 {
		t.Fatalf("直しを始めた時点で回していない: %q %v", got, r.chk.guarded)
	}
	passed := guardEnd(t, 3, domain.StepImplement, domain.GatePass, result.Step{Implement: &result.Implement{Commits: []string{"c0"}}})
	r = guardRig(t, true, nil, passed)
	if got := mustRun(t, r, orderFor(domain.StepImplement)).Result.Implement.GuardRefused; len(got) != 0 || len(r.chk.guarded) != 0 {
		t.Fatalf("済んだ直しにガードを求めた: %q", got)
	}
}

func TestWithoutTheGuardCommandTheFixIsNotCheckedButThePullSaysSo(t *testing.T) {
	r := guardRig(t, false, []result.FindingReply{{Finding: "f1", Action: "fixed", Evidence: "a.go"}})
	if got := mustRun(t, r, orderFor(domain.StepImplement)).Result.Implement.GuardRefused; len(got) != 0 || len(r.chk.guarded) != 0 {
		t.Fatalf("設定が無いのに求めた: %q %v", got, r.chk.guarded)
	}
	for _, guarded := range []bool{false, true} {
		r = newRig(append(checkedOn("tree0"), highReview(t, 5)), nil, nil)
		r.deps.Guarded = guarded
		note := ""
		r.deps.RenderBrief = func(_ domain.StepID, in BriefInputs) (string, error) {
			note = in.GuardNote
			return "本文", nil
		}
		mustRun(t, r, orderFor(domain.StepPublish))
		if strings.Contains(note, "直しを守る試験") == guarded {
			t.Fatalf("設定 %v で断り書きが %q", guarded, note)
		}
	}
}

func TestAGuardIsAcceptedOnlyWhenBothRunsAgreeOnPassAfterAndFailBefore(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		draw := func(label string) []guardTrial {
			runs := make([]guardTrial, guardTries)
			for i := range runs {
				runs[i].passed = rapid.Bool().Draw(t, label+"通る")
				if rapid.IntRange(0, 5).Draw(t, label+"回せない") == 0 {
					runs[i].err = errors.New("回せない")
				}
			}
			return runs
		}
		after, before := draw("後"), draw("前")
		ok := true
		for i := 0; i < guardTries; i++ {
			ok = ok && after[i].err == nil && after[i].passed && before[i].err == nil && !before[i].passed
		}
		if got := guardVerdict(after, before); (got == message.Text{}) != ok {
			t.Fatalf("後 %+v 前 %+v で %q", after, before, got.In(message.Japanese))
		}
	})
}

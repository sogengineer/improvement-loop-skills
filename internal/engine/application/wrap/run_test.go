//declscope:core

package wrap

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"pgregory.net/rapid"
)

func mustRun(t testing.TB, r *rig, o shape.Order) shape.Outcome {
	t.Helper()
	if err := Run(context.Background(), r.deps, o); err != nil {
		t.Fatalf("Run: %v", err)
	}
	return r.out.wrote[o.ResultPath]
}

func TestImplementSliceCollectsFactsAndJoinsTheThemeBranch(t *testing.T) {
	r := newRig(nil, &result.Step{Implement: &result.Implement{}}, nil)
	r.wt.commits, r.wt.files = []string{"c1", "c2"}, []string{"a.go"}
	r.deps.Declared = func([]domain.Entry, int, string, string) []string { return []string{"a.go"} }
	o := orderFor(domain.StepImplement)
	o.Slice = "s1"
	got := mustRun(t, r, o)
	impl := got.Result.Implement
	if got.Reason != domain.ReplyRecorded || len(impl.Commits) != 2 || impl.Files[0] != "a.go" || !impl.Merged {
		t.Fatalf("結果 %+v", got)
	}
	if !r.wt.merged["/theme/"+ThemeBranch(o)+"<-"+SliceBranch(o)] || !r.wt.merged["/w<-main"] {
		t.Fatalf("取り込み %v", r.wt.merged)
	}
	if got.Usage.Input() != 1 {
		t.Fatalf("使用量 %+v", got.Usage)
	}
}

func TestImplementConflictsAreReportedNotMerged(t *testing.T) {
	r := newRig(nil, &result.Step{Implement: &result.Implement{}}, nil)
	o := orderFor(domain.StepImplement)
	o.Slice = "s1"
	r.wt.conflicts = map[string][]string{"/theme/" + ThemeBranch(o) + "<-" + SliceBranch(o): {"x.go"}}
	got := mustRun(t, r, o)
	if got.Result.Implement.Merged || got.Result.Implement.Conflicts[0] != "x.go" {
		t.Fatalf("結果 %+v", got.Result.Implement)
	}
}

func TestAgentFailuresChooseTheEndingReason(t *testing.T) {
	cases := map[string]struct {
		err    error
		reply  string
		reason domain.Reason
	}{
		"usage":    {&UsageLimitError{WakeAt: "T"}, "", domain.UsageLimit},
		"provider": {&ProviderDownError{WakeAt: "T"}, "", domain.ProviderDown},
		"denied":   {&DeniedError{Operations: []string{"Bash"}}, "", domain.PermissionDenied},
		"other":    {errors.New("x"), "", domain.NoReply},
		"empty":    {nil, "", domain.NoReply},
	}
	for name, c := range cases {
		r := newRig(nil, &result.Step{}, nil)
		r.ag.err, r.ag.reply = c.err, c.reply
		got := mustRun(t, r, orderFor(domain.StepReview))
		if got.Reason != c.reason || got.Result != nil {
			t.Fatalf("%s: %+v", name, got)
		}
	}
}

func TestRefusedReplyCarriesTheProblems(t *testing.T) {
	r := newRig(nil, nil, []string{"欄が足りない"})
	got := mustRun(t, r, orderFor(domain.StepReview))
	if got.Reason != domain.ReplyRefused || got.Refusal[0] != "欄が足りない" {
		t.Fatalf("結果 %+v", got)
	}
}

func TestRoundStepsUseNoWorktree(t *testing.T) {
	r := newRig(nil, &result.Step{Intake: &result.Intake{}}, nil)
	mustRun(t, r, orderFor(domain.StepIntake))
	if len(r.wt.prepared) != 0 {
		t.Fatalf("作業の場所 %v", r.wt.prepared)
	}
}

func checkRan(check, tree string, passed bool) domain.Entry {
	return domain.NewCheckRanEntry(domain.NewStamp(1, 1, "r1/t", 1), check, tree, passed, 3, "")
}

func TestCheckReusesPassedTreeAndRunsTheRestEvenAfterAFailure(t *testing.T) {
	r := newRig([]domain.Entry{checkRan("A", "tree0", true), checkRan("B", "other", true)}, nil, nil)
	r.chk.planned = []string{"A", "B", "C"}
	r.chk.failing = map[string]bool{"B": true}
	r.chk.fullRunReason = "検査の表を変えた"
	got := mustRun(t, r, orderFor(domain.StepCheck))
	if len(r.chk.ran) != 2 || !got.Checks[0].Reused || got.Checks[1].Passed || !got.Checks[2].Passed {
		t.Fatalf("結果 %+v ran=%v", got.Checks, r.chk.ran)
	}
	for _, c := range got.Checks {
		if c.FullRunReason != r.chk.fullRunReason {
			t.Fatalf("すべて回す理由が組 %s に無い: %+v", c.Check, got.Checks)
		}
	}
	if got.Result.Check.Passed || got.Result.Check.Tree != "tree0" || got.Result.Check.Failures == "" {
		t.Fatalf("検査 %+v", got.Result.Check)
	}
	if got.Usage.Missing() == "" {
		t.Fatal("エンジンのステップは使用量が取れない訳を持つ")
	}
}

// WHY: 公開の前に、今の木（替え玉は tree0）で検査が通った記録を置く。検査を通っていない木は押し上げない
func checkedOn(tree string) []domain.Entry {
	ended, err := domain.NewJudgedEntry(domain.NewStamp(1, 1, "r1/t", 3), domain.NewRun(domain.StepCheck, domain.NewTarget("t", ""), 1), domain.GatePass, false, "{}")
	if err != nil {
		panic(err)
	}
	return []domain.Entry{domain.NewCheckRanEntry(domain.NewStamp(1, 1, "r1/t", 3), "go", tree, true, 1, ""), ended}
}

func TestPublishCreatesOnePullAndReportsFacts(t *testing.T) {
	r := newRig(checkedOn("tree0"), nil, nil)
	got := mustRun(t, r, orderFor(domain.StepPublish))
	p := got.Result.Publish
	if p.Number != 7 || p.State != "draft" || p.Head != "head0" || p.MainHead != "main" || p.Tree != "tree0" || r.ag.calls != 0 {
		t.Fatalf("結果 %+v", p)
	}
}

func TestOnlyPublishFetchesCommitsAddedToTheBranch(t *testing.T) {
	r := newRig(checkedOn("tree0"), &result.Step{Implement: &result.Implement{}}, nil)
	mustRun(t, r, orderFor(domain.StepImplement))
	mustRun(t, r, orderFor(domain.StepCheck))
	mustRun(t, r, orderFor(domain.StepReview))
	if r.wt.fetches != 0 {
		t.Fatalf("公開の前に %d 回取ってきた", r.wt.fetches)
	}
	if mustRun(t, r, orderFor(domain.StepPublish)); r.wt.fetches != 1 {
		t.Fatalf("公開で取ってきた回数 %d", r.wt.fetches)
	}
}

func TestPublishConflictIsRefusedWithoutPublishing(t *testing.T) {
	r := newRig(nil, nil, nil)
	r.wt.conflicts = map[string][]string{"/w<-main": {"x.go"}}
	got := mustRun(t, r, orderFor(domain.StepPublish))
	if got.Result.Publish.Refused == "" || r.pub.pushes != 0 {
		t.Fatalf("結果 %+v", got.Result.Publish)
	}
}

func TestPublishRefusalFromTheOutletIsRecorded(t *testing.T) {
	r := newRig(checkedOn("tree0"), nil, nil)
	r.pub.refuse = "既存 PR が draft でない"
	got := mustRun(t, r, orderFor(domain.StepPublish))
	if got.Result.Publish.Refused != "既存 PR が draft でない" {
		t.Fatalf("結果 %+v", got.Result.Publish)
	}
}

func TestPublishDoesNothingForAMergedPull(t *testing.T) {
	r := newRig(nil, nil, nil)
	r.pub.number, r.pub.state = 3, "merged"
	got := mustRun(t, r, orderFor(domain.StepPublish))
	if r.pub.pushes != 0 || got.Result.Publish.State != "merged" || got.Result.Publish.Number != 3 {
		t.Fatalf("結果 %+v", got.Result.Publish)
	}
}

func TestPublishReportsAMergedPullEvenWhenMainConflicts(t *testing.T) {
	r := newRig(nil, nil, nil)
	r.pub.number, r.pub.state = 3, "merged"
	r.wt.conflicts = map[string][]string{"/w<-main": {"x.go"}}
	got := mustRun(t, r, orderFor(domain.StepPublish))
	if p := got.Result.Publish; p.Refused != "" || p.State != "merged" || r.pub.pushes != 0 {
		t.Fatalf("結果 %+v", p)
	}
}

func TestPublishRerunsKeepOnePullAndTheFirstBody(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		r := newRig(checkedOn("tree0"), nil, nil)
		reruns := rapid.IntRange(1, 6).Draw(t, "reruns")
		for i := 0; i < reruns; i++ {
			r.pub.crashAfterPush = rapid.Bool().Draw(t, "crash")
			err := Run(context.Background(), r.deps, orderFor(domain.StepPublish))
			if r.pub.crashAfterPush && err == nil {
				t.Fatal("落ちたのに成功した")
			}
		}
		if r.pub.creates != 1 || len(r.pub.bodies) != 1 {
			t.Fatalf("PR %d 本・本文 %d 回", r.pub.creates, len(r.pub.bodies))
		}
	})
}

func TestLeftFindingsKeepLowOnesAndTheRebuttedOnesWithTheirReason(t *testing.T) {
	rows := []struct {
		id           domain.StepID
		lane, result string
	}{
		{domain.StepReview, "r1/t", `{"review":{"findings":[{"id":"f1","severity":"medium","location":"a.go:1","text":"退ける"}]}}`},
		{domain.StepImplement, "r1/t/main-1", `{"implement":{"replies":[{"finding":"f1","action":"rebutted","evidence":"呼ばれない"}]}}`},
		{domain.StepReview, "r1/t", `{"review":{"findings":[{"id":"f2","severity":"low","location":"b.go","text":"名が長い"}]}}`},
	}
	entries := make([]domain.Entry, 0, len(rows))
	for i, r := range rows {
		ended, err := domain.NewJudgedEntry(domain.NewStamp(1, 1, r.lane, int64(i+1)), domain.NewRun(r.id, domain.NewTarget("t", ""), 1), domain.GatePass, false, r.result)
		if err != nil {
			t.Fatal(err)
		}
		entries = append(entries, ended)
	}
	want := []string{"b.go（深刻度 low）: 名が長い", "a.go:1（深刻度 medium）: 退ける（実装はこの指摘を退けた。理由: 呼ばれない）"}
	if got := LeftFindings(entries, "r1/t"); !slices.Equal(got, want) {
		t.Fatalf("残した指摘 %q", got)
	}
}

func TestPublishNeverPushesAnUncheckedTree(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		checked := rapid.SampledFrom([]string{"", "tree0", "older"}).Draw(t, "checked")
		var entries []domain.Entry
		if checked != "" {
			entries = checkedOn(checked)
		}
		r := newRig(entries, nil, nil)
		o := orderFor(domain.StepPublish)
		if err := Run(context.Background(), r.deps, o); err != nil {
			t.Fatalf("Run: %v", err)
		}
		got := r.out.wrote[o.ResultPath]
		if pushed := r.pub.pushes > 0; pushed != (checked == "tree0") {
			t.Fatalf("検査の木 %q・今の木 tree0 で押し上げた %v", checked, pushed)
		}
		if got.Result.Publish.Tree != "tree0" {
			t.Fatalf("結果の木 %q", got.Result.Publish.Tree)
		}
	})
}

func TestBranchNamesAreFeaturePrefixedAndSafe(t *testing.T) {
	o := shape.Order{Round: 2, Theme: "a b/c", Slice: "s 1"}
	if !strings.HasPrefix(ThemeBranch(o), "feature/r2-a-b-c-") || !strings.HasPrefix(SliceBranch(o), "feature/r2-a-b-c-s-1-") || !refSafe.MatchString(SliceBranch(o)) {
		t.Fatalf("%s %s", ThemeBranch(o), SliceBranch(o))
	}
}

func TestPrepareCommandRunsInTheWorktreeBeforeEveryLaneStep(t *testing.T) {
	r := newRig(nil, &result.Step{Implement: &result.Implement{}}, nil)
	r.deps.Prepare = "prepare-command"
	r.ag.onRun = func() {
		if len(r.chk.ran) != 1 || r.chk.ran[0] != "prepare-command" {
			t.Fatalf("エージェントの前に準備を回していない: %v", r.chk.ran)
		}
	}
	mustRun(t, r, orderFor(domain.StepImplement))
	r.chk.ran, r.ag.onRun = nil, nil
	mustRun(t, r, orderFor(domain.StepIntake))
	if len(r.chk.ran) != 0 {
		t.Fatalf("周のステップで準備を回した: %v", r.chk.ran)
	}
	r.chk.failing = map[string]bool{"prepare-command": true}
	r.ag.calls = 0
	if err := Run(context.Background(), r.deps, orderFor(domain.StepDesign)); err == nil || r.ag.calls != 0 {
		t.Fatalf("準備が落ちても進んだ: %v（エージェントを %d 回起こした）", err, r.ag.calls)
	}
}

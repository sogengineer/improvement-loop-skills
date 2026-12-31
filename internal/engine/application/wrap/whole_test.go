//declscope:core

package wrap

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

const wholeName = "implement-check-command"

var (
	errWholeFail   = fmt.Errorf("違反: a.go:3: x %w", CheckExitError(1))
	errWholeCannot = errors.New("起こせない")
)

func wholeAnswer(how string) (bool, error) {
	switch how {
	case "通る":
		return true, nil
	case "落ちる":
		return false, errWholeFail
	}
	return false, errWholeCannot
}

// WHY: n 回目の確かめの結果を hows[n] にする。足りない回は通る
func wholeRig(entries []domain.Entry, reply *result.Step, hows ...string) *rig {
	r := newRig(entries, reply, nil)
	r.deps.Rules = wholeName
	r.deps.Defects = func([]domain.Entry, int, string) int { return 0 }
	r.deps.Declared = func([]domain.Entry, int, string, string) []string { return []string{"a.go"} }
	r.wt.commits, r.wt.files = []string{"c1"}, []string{"a.go"}
	calls := 0
	r.chk.answer = func(string) (bool, error) {
		calls++
		if calls > len(hows) {
			return true, nil
		}
		return wholeAnswer(hows[calls-1])
	}
	r.ag.onRun = func() { r.wt.tree = "tree1" }
	return r
}

func wholeOrder(slice string) shape.Order {
	o := orderFor(domain.StepImplement)
	o.Slice = slice
	return o
}

func wholeReply(defect string, questions int) *result.Step {
	res := &result.Step{Implement: &result.Implement{Defect: defect}}
	for i := 0; i < questions; i++ {
		res.Questions = append(res.Questions, result.Question{ID: "q"})
	}
	return res
}

func wholeJoined(r *rig, o shape.Order) bool {
	return r.wt.merged["/theme/"+ThemeBranch(o)+"<-"+SliceBranch(o)]
}

func TestTheSliceIsKeptOutOnlyWhenItsOwnWorkBreaksTheRules(t *testing.T) {
	hows := []string{"通る", "落ちる", "起こせない"}
	for _, start := range hows {
		for _, end := range hows {
			for _, c := range []struct {
				name, defect     string
				questions, taken int
			}{{"仕上がった", "", 0, 0}, {"問い", "", 1, 0}, {"受け付ける申告", "誤り", 0, 0},
				{"2回目の申告", "誤り", 0, 1}, {"申告と問い", "誤り", 1, 0}} {
				for _, slice := range []string{"s1", "", "main-2"} {
					r := wholeRig(nil, wholeReply(c.defect, c.questions), start, end)
					r.deps.Defects = func([]domain.Entry, int, string) int { return c.taken }
					o := wholeOrder(slice)
					got := mustRun(t, r, o)
					im := got.Result.Implement
					violated := start == "通る" && end == "落ちる"
					accepted := c.defect != "" && c.questions == 0 && c.taken == 0
					blocked := violated && !accepted
					at := fmt.Sprintf("始まり %s・終わり %s・返答 %s・スライス %q", start, end, c.name, slice)
					if im.Merged == blocked {
						t.Fatalf("%s: 取り込み %v（違反 %v）", at, im.Merged, violated)
					}
					if slice != "" && wholeJoined(r, o) == blocked {
						t.Fatalf("%s: テーマへの取り込み %v", at, r.wt.merged)
					}
					want := 2
					if start == "起こせない" {
						want = 1
					}
					if len(r.chk.ran) != want {
						t.Fatalf("%s: 回した回数 %d（%d のはず）", at, len(r.chk.ran), want)
					}
					skipped := start == "起こせない" || end == "起こせない"
					if skipped != (im.Rules != nil && im.Rules.Skipped != "") || violated != (im.Rules != nil && im.Rules.Violation != "") {
						t.Fatalf("%s: 結果の rules %+v", at, im.Rules)
					}
				}
			}
		}
	}
}

func TestARunThatCouldNotStartLeavesNoCheckRanRow(t *testing.T) {
	r := wholeRig(nil, wholeReply("", 0), "起こせない")
	got := mustRun(t, r, wholeOrder("s1"))
	if len(got.Checks) != 0 || got.Result.Implement.Rules.Skipped != "起こせない" || r.ag.calls != 1 {
		t.Fatalf("回せないときは訳を残して進む: %+v %+v", got.Checks, got.Result.Implement.Rules)
	}
}

func TestTheRulesAreNotRunWithoutACommitAConflictOrOutsideTheDeclaration(t *testing.T) {
	for name, set := range map[string]func(*rig, shape.Order){
		"コミットが無い": func(r *rig, _ shape.Order) { r.wt.commits = nil },
		"衝突が残る": func(r *rig, o shape.Order) {
			r.wt.conflicts = map[string][]string{"/w<-feature/" + LaneName("r1/t"): {"x"}}
		},
		"宣言の外": func(r *rig, _ shape.Order) { r.wt.files = []string{"b.go"} },
	} {
		r := wholeRig(nil, wholeReply("", 0))
		set(r, wholeOrder("s1"))
		mustRun(t, r, wholeOrder("s1"))
		if len(r.chk.ran) != 1 {
			t.Fatalf("%s: 始まりのほかに回した: %v", name, r.chk.ran)
		}
	}
}

func TestTheStartingResultStaysThatOfBeforeTheFirstAgent(t *testing.T) {
	asked, err := domain.NewJudgedEntry(domain.NewStamp(2, 1, "r1/t", 4), domain.NewRun(domain.StepImplement, domain.NewTarget("t", "s1"), 1), domain.GateAsk, false, "{}")
	if err != nil {
		t.Fatal(err)
	}
	for name, entries := range map[string][]domain.Entry{"2回目の試行": {domain.NewReapedEntry(domain.NewStamp(1, 1, "r1/t", 4), domain.NewRun(domain.StepImplement, domain.NewTarget("t", "s1"), 1), domain.NoReply, false)},
		"問いの後": {asked}, "返答を断られた後": {domain.NewReapedEntry(domain.NewStamp(1, 1, "r1/t", 4), domain.NewRun(domain.StepImplement, domain.NewTarget("t", "s1"), 1), domain.ReplyRefused, false)}} {
		r := wholeRig(nil, wholeReply("", 0), "通る", "落ちる", "落ちる")
		mustRun(t, r, wholeOrder("s1"))
		r.deps.Entries = func() ([]domain.Entry, error) { return entries, nil }
		o := wholeOrder("s1")
		o.Token, o.ResultPath = 9, "/out/again"
		got := mustRun(t, r, o)
		if len(r.chk.ran) != 3 || got.Result.Implement.Rules.Violation == "" || got.Result.Implement.Merged {
			t.Fatalf("%s: 前の違反が始まる前からと扱われた: %v %+v", name, r.chk.ran, got.Result.Implement.Rules)
		}
	}
}

func TestACrashDuringTheStartingCheckMakesItRunAgainBeforeTheAgent(t *testing.T) {
	r := wholeRig(nil, wholeReply("", 0))
	r.chk.answer = func(string) (bool, error) { panic("落ちた") }
	func() {
		defer func() { _ = recover() }()
		_ = Run(context.Background(), r.deps, wholeOrder("s1")) // WHY: 落ちる呼び出しで、戻り値は来ない
	}()
	if r.ag.calls != 0 || len(r.out.wrote) != 0 {
		t.Fatalf("始まりの結果が残る前にエージェントが動いた: %d %v", r.ag.calls, r.out.wrote)
	}
	var seen []string
	r.chk.answer = func(string) (bool, error) {
		seen = append(seen, "確かめ")
		return true, nil
	}
	r.ag.onRun = func() { seen = append(seen, "エージェント") }
	mustRun(t, r, wholeOrder("s1"))
	if len(seen) < 2 || seen[0] != "確かめ" || seen[1] != "エージェント" {
		t.Fatalf("起こし直しの順 %v", seen)
	}
}

func TestTheAgentIsNotStartedWhenTheStartingResultCannotBeKept(t *testing.T) {
	r := wholeRig(nil, wholeReply("", 0))
	r.out.fail = errors.New("書けない")
	if err := Run(context.Background(), r.deps, wholeOrder("s1")); err == nil || r.ag.calls != 0 {
		t.Fatalf("控えを書けないのに進んだ: %v %d", err, r.ag.calls)
	}
}

func TestTheSlotIsFreedBeforeTheStartingCheckAndTheAgent(t *testing.T) {
	r := wholeRig(nil, wholeReply("", 0))
	var seen []string
	r.deps.FreeSlot = func() { seen = append(seen, "空ける") }
	r.chk.onRun = func() { seen = append(seen, "確かめ") }
	r.ag.onRun = func() { seen, r.wt.tree = append(seen, "エージェント"), "tree1" }
	mustRun(t, r, wholeOrder("s1"))
	if !slices.Equal(seen, []string{"空ける", "確かめ", "エージェント", "確かめ"}) {
		t.Fatalf("順 %v", seen)
	}
}

func TestTheSameTreeIsNotCheckedTwice(t *testing.T) {
	r := wholeRig(nil, wholeReply("", 0))
	r.ag.onRun = nil
	got := mustRun(t, r, wholeOrder("s1"))
	if len(r.chk.ran) != 1 || len(got.Checks) != 2 || !got.Checks[1].Reused {
		t.Fatalf("始まりと終わりが同じ木: %v %+v", r.chk.ran, got.Checks)
	}
	passed := domain.NewCheckRanEntry(domain.NewStamp(1, 1, "r1/t/a", 2), wholeName, "tree0", true, 1, "")
	next := wholeRig([]domain.Entry{passed}, wholeReply("", 0))
	mustRun(t, next, wholeOrder("s2"))
	if len(next.chk.ran) != 1 {
		t.Fatalf("前のスライスが通した木から始まるのに始まりを回した: %v", next.chk.ran)
	}
}

func TestARaisedLimitLetsTheSliceInAfterTheQuestion(t *testing.T) {
	r := wholeRig(nil, wholeReply("", 1), "通る", "落ちる", "通る")
	o := wholeOrder("s1")
	if got := mustRun(t, r, o); got.Result.Implement.Merged || wholeJoined(r, o) {
		t.Fatal("違反のある問いの返答を取り込んだ")
	}
	r.deps.CheckReply = func(domain.StepID, string) (*result.Step, []string) { return wholeReply("", 0), nil }
	r.wt.tree, r.ag.onRun = "tree2", nil
	o.Token, o.ResultPath = 9, "/out/again"
	if got := mustRun(t, r, o); !got.Result.Implement.Merged || !wholeJoined(r, o) {
		t.Fatalf("通る木を取り込まない: %+v", got.Result.Implement)
	}
}

func TestTheStartingFailureReachesTheBrief(t *testing.T) {
	r := wholeRig(nil, wholeReply("", 0), "落ちる")
	var told []string
	r.deps.RenderBrief = func(_ domain.StepID, in BriefInputs) (string, error) {
		told = append(told, in.RulesBefore)
		return "依頼文", nil
	}
	mustRun(t, r, wholeOrder("s1"))
	o := wholeOrder("s1")
	o.Token, o.ResultPath = 9, "/out/again"
	mustRun(t, r, o)
	excerpt := errWholeFail.Error()
	if !slices.Equal(told, []string{excerpt, excerpt}) {
		t.Fatalf("始まる前から落ちている所が依頼文に渡らない: %q", told)
	}
}

func TestNothingChangesWithoutTheSetting(t *testing.T) {
	r := wholeRig(nil, wholeReply("", 0))
	r.deps.Rules = ""
	var told string
	r.deps.RenderBrief = func(_ domain.StepID, in BriefInputs) (string, error) {
		told = in.RulesBefore
		return "依頼文", nil
	}
	o := wholeOrder("s1")
	got := mustRun(t, r, o)
	if len(r.chk.ran) != 0 || len(got.Checks) != 0 || got.Result.Implement.Rules != nil || told != "" || len(r.out.wrote) != 1 {
		t.Fatalf("設定が無いのに動いた: %v %+v %v", r.chk.ran, got, r.out.wrote)
	}
}

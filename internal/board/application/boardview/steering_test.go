//declscope:core

package boardview_test

import (
	"reflect"
	"slices"
	"strconv"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardview"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

const steeredLane = "r1/甲"

func (r *record) steer(text string) {
	r.t.Helper()
	if !r.add(domain.NewSteeredEntry(r.stamp(steeredLane, 0), text)) {
		r.t.Fatalf("指定を積めない: %s", text)
	}
}

func steerRecord(t *testing.T) *record {
	r := newRecord(t, 1)
	r.intake("r1", "甲")
	return r
}

func implemented() result.Step {
	return result.Step{Implement: &result.Implement{Commits: []string{"c"}, Files: []string{"a"}}}
}

func accepted(verdicts map[string]string) result.Step {
	out := &result.Accept{Criteria: []result.CriterionVerdict{}}
	for id, v := range verdicts {
		out.Criteria = append(out.Criteria, result.CriterionVerdict{ID: id, Verdict: v, Evidence: "証拠"})
	}
	return result.Step{Accept: out}
}

// WHY: 0=設計の前 1=設計 2=スライス 3=検査 4=レビュー 5=受け入れ まで進める
func (r *record) until(count int) *record {
	steps := []func(){
		func() { r.run(steeredLane, domain.StepDesign, 1, domain.GatePass, designResult(one)) },
		func() { r.run(steeredLane+"/s1", domain.StepImplement, 1, domain.GatePass, implemented()) },
		func() { r.run(steeredLane, domain.StepCheck, 1, domain.GatePass, result.Step{}) },
		func() {
			r.run(steeredLane, domain.StepReview, 1, domain.GatePass, result.Step{Review: &result.Review{}})
		},
		func() {
			r.run(steeredLane, domain.StepAccept, 1, domain.GatePass, accepted(map[string]string{"c": "met"}))
		},
	}
	for _, step := range steps[:count] {
		step()
	}
	return r
}

func steersAndDone(t *testing.T, r *record) (int, []bool) {
	t.Helper()
	items := r.detail(t, steeredLane).Steering.Items
	done := make([]bool, 0, len(items))
	for _, steer := range items {
		done = append(done, steer.Done)
	}
	return themeOf(t, r.view(boardview.Snapshot{Held: true}), "甲").Steers, done
}

func TestSteeringIsCountedUntilTheDesignOrTheFixTakesIt(t *testing.T) {
	r := steerRecord(t)
	want := func(when string, count int, done ...bool) {
		t.Helper()
		if n, got := steersAndDone(t, r); n != count || !slices.Equal(got, append([]bool{}, done...)) {
			t.Errorf("%s: %d %v", when, n, got)
		}
	}
	want("指定なし", 0)
	r.steer("設計の前")
	want("設計の前", 1, false)
	r.issue(steeredLane, domain.StepDesign)
	r.steer("設計の途中")
	r.end(steeredLane, domain.GatePass, designResult(one, result.SlicePlan{ID: "s2", Needs: []string{"s1"}, Files: []string{"b"}}))
	want("設計の後", 1, true, false)
	r.run(steeredLane+"/s1", domain.StepImplement, 1, domain.GatePass, implemented())
	r.steer("スライスの間")
	r.run(steeredLane+"/s2", domain.StepImplement, 1, domain.GatePass, implemented())
	r.run(steeredLane, domain.StepCheck, 1, domain.GatePass, result.Step{})
	r.issue(steeredLane, domain.StepReview)
	r.steer("レビューの間")
	r.end(steeredLane, domain.GatePass, result.Step{Review: &result.Review{}})
	want("レビューの後", 3, true, false, false, false)
	r.run(steeredLane, domain.StepImplement, 1, domain.GatePass, implemented())
	want("直しの後", 0, true, true, true, true)
}

func TestAnAbandonedThemeCountsNoSteering(t *testing.T) {
	r := steerRecord(t)
	r.run(steeredLane, domain.StepDesign, 1, domain.GateAsk, result.Step{})
	r.steer("後で")
	r.add(domain.NewInstructionEntry(r.stamp(steeredLane, 0), domain.Abandon))
	if th := themeOf(t, r.view(boardview.Snapshot{Held: true}), "甲"); th.State != "abandoned" || th.Steers != 0 {
		t.Fatalf("やめた要求: %+v", th)
	}
}

func TestSteeringSaysWhyItCannotBeSent(t *testing.T) {
	refusal := func(r *record) string { return r.detail(t, steeredLane).Steering.Refused }
	open, full, old := steerRecord(t), steerRecord(t), steerRecord(t)
	for i := range [20]struct{}{} {
		full.steer(strconv.Itoa(i))
	}
	old.add(domain.NewBootedEntry(old.at, false).WithEngineVersion(""))
	publishing := steerRecord(t).until(5)
	publishing.issue(steeredLane, domain.StepPublish)
	closed := steerRecord(t).until(5)
	closed.run(steeredLane, domain.StepPublish, 1, domain.GatePass, result.Step{Publish: &result.Publish{Number: 1, State: "open"}})
	got := []string{refusal(open), refusal(full), refusal(old), refusal(publishing), refusal(closed)}
	if want := []string{"", "full", "old_runner", "publishing", "closed"}; !slices.Equal(got, want) {
		t.Fatalf("送れない訳 %q（%q のはず）", got, want)
	}
}

func groupOf(groups []boardview.Group, kind string) []string {
	for _, g := range groups {
		if g.Kind == kind {
			return g.Items
		}
	}
	return nil
}

func TestEachStationReceivesOnlyTheSteeringThatHadArrived(t *testing.T) {
	const first, later = "docs/a.md を直す\n2行目（src/x.ts） → そのまま", "後から届いた"
	r := steerRecord(t)
	r.steer("  " + first + "\n")
	r.add(domain.NewEscalatedEntry(r.stamp(steeredLane, 0), domain.LimitReached, domain.ReplyRecorded, 0))
	if !r.add(domain.NewInstructionEntry(r.stamp(steeredLane, 0), domain.Retry).WithNote("人の指示の字")) {
		t.Fatal("指示を積めない")
	}
	r.issue(steeredLane, domain.StepDesign)
	r.steer(later)
	r.end(steeredLane, domain.GatePass, designResult(one))
	r.run(steeredLane+"/s1", domain.StepImplement, 1, domain.GatePass, implemented())
	handoffs := r.detail(t, steeredLane).Handoffs
	design, implement := handoffs[0].Received, handoffs[1].Received
	if got := groupOf(design, "steering"); !reflect.DeepEqual(got, []string{first}) {
		t.Errorf("設計が受け取った指定 %q", got)
	}
	if got := groupOf(implement, "steering"); !reflect.DeepEqual(got, []string{first, later}) {
		t.Errorf("実装が受け取った指定 %q", got)
	}
	if got := groupOf(design, "instruction"); !slices.Equal(got, []string{"人の指示の字"}) {
		t.Errorf("人の指示に混ざった %q", got)
	}
}

func TestSteeringIsJudgedLikeACriterion(t *testing.T) {
	const text = "保存の失敗を docs/a.md に書く"
	for name, c := range map[string]struct {
		verdict         string
		met, unmet, fix []string
		count           int
	}{
		"満たした":  {verdict: "met", met: []string{text}, unmet: []string{"条件"}, fix: []string{"条件"}, count: 1},
		"満たさない": {verdict: "unmet", unmet: []string{"条件", text}, fix: []string{"条件", text}, count: 2},
		"判定が無い": {unmet: []string{"条件", text}, fix: []string{"条件"}, count: 2},
	} {
		r := steerRecord(t)
		r.steer(text)
		r.until(4)
		verdicts := map[string]string{"c": "unmet"}
		if c.verdict != "" {
			verdicts["steer-1"] = c.verdict
		}
		r.steer("まだ取り込んでいない指定")
		// WHY: 記録の判定の順は map の順にしないと決めておく
		out := accepted(verdicts)
		slices.SortFunc(out.Accept.Criteria, func(a, b result.CriterionVerdict) int { return len(a.ID) - len(b.ID) })
		r.run(steeredLane, domain.StepAccept, 1, domain.GateBack, out)
		r.issue(steeredLane, domain.StepImplement)
		d := r.detail(t, steeredLane)
		accept, fix := d.Handoffs[4], d.Handoffs[5]
		if got := groupOf(accept.Sent, "met"); !slices.Equal(got, c.met) {
			t.Errorf("%s: 満たした %q", name, got)
		}
		if got := groupOf(accept.Sent, "unmet"); !slices.Equal(got, c.unmet) {
			t.Errorf("%s: 満たさない %q", name, got)
		}
		if accept.Back == nil || accept.Back.Kind != "criteria" || accept.Back.Count != c.count {
			t.Errorf("%s: 戻り %+v", name, accept.Back)
		}
		if got := groupOf(fix.Received, "fix"); !slices.Equal(got, c.fix) {
			t.Errorf("%s: 直しが受け取った物 %q", name, got)
		}
		if !slices.Equal(d.Criteria, []string{"条件"}) || !slices.Equal(groupOf(accept.Received, "criteria"), []string{"条件"}) {
			t.Errorf("%s: 設計の条件に指定が混ざった %q", name, d.Criteria)
		}
	}
}

func backAt(t *testing.T, r *record, at int) *boardview.Back {
	t.Helper()
	return r.detail(t, steeredLane).Handoffs[at].Back
}

func TestAStationIsSentBackWhenTheNextImplementIsTheSteeringFix(t *testing.T) {
	want := &boardview.Back{Kind: "steering", Count: 2}
	for name, count := range map[string]int{"検査": 3, "レビュー": 4, "受け入れ": 5} {
		r := steerRecord(t).until(count)
		r.steer("一")
		r.steer("二")
		at := count - 1
		if got := backAt(t, r, at); !reflect.DeepEqual(got, want) {
			t.Errorf("%sの後（起動の前）: %+v", name, got)
		}
		r.issue(steeredLane, domain.StepImplement)
		r.steer("三")
		got := r.detail(t, steeredLane).Handoffs[at]
		if !reflect.DeepEqual(got.Back, want) || got.End == nil || *got.End != "pass" {
			t.Errorf("%sの後（起動の後）: %+v %v", name, got.Back, got.End)
		}
	}
}

func TestAStationKeepsItsOwnReasonAndSlicesNeverGoBack(t *testing.T) {
	r := steerRecord(t).until(3)
	r.issue(steeredLane, domain.StepReview)
	r.steer("一")
	r.end(steeredLane, domain.GateBack, result.Step{Review: &result.Review{Findings: []result.Finding{{Severity: "high", Text: "指摘"}}}})
	r.issue(steeredLane, domain.StepImplement)
	if got := backAt(t, r, 3); got == nil || got.Kind != "findings" {
		t.Errorf("自分の理由: %+v", got)
	}
	s := steerRecord(t).until(1)
	s.steer("一")
	s.run(steeredLane+"/s1", domain.StepImplement, 1, domain.GatePass, implemented())
	s.issue(steeredLane, domain.StepImplement)
	for _, h := range s.detail(t, steeredLane).Handoffs {
		if h.Back != nil {
			t.Errorf("スライスの続きの直しで戻りが付いた: %+v", h.Back)
		}
	}
}

func TestTheNextRoundExistsOnlyUntilTheLastIntakeStarts(t *testing.T) {
	r := newRecord(t, 2)
	want := func(when string, next bool) {
		t.Helper()
		if got := r.view(boardview.Snapshot{Held: true}).NextRound; got != next {
			t.Errorf("%s: %v", when, got)
		}
	}
	want("1周目の受け付けの前", true)
	r.issue("r1", domain.StepIntake)
	want("1周目の受け付けの最中", true)
	r.end("r1", domain.GatePass, result.Step{Intake: &result.Intake{}})
	want("1周目の受け付けの後", true)
	r.run("r1", domain.StepRetro, 1, domain.GatePass, result.Step{})
	want("最後の周の受け付けの前", true)
	r.issue("r2", domain.StepIntake)
	want("最後の周の受け付けの後", false)
	r.end("r2", domain.GatePass, result.Step{Intake: &result.Intake{}})
	r.run("r2", domain.StepRetro, 1, domain.GatePass, result.Step{})
	want("全部閉じた後", false)
}

func TestOnlyRequestsPlacedAfterTheLastIntakeAreQueued(t *testing.T) {
	r := newRecord(t, 2)
	inbox := []boardview.Queued{{Name: "a", At: int64(r.at)}, {Name: "b", At: int64(r.at) + 1}}
	names := func() []string {
		queued := r.view(boardview.Snapshot{Held: true, Inbox: inbox}).Queued
		out := make([]string, 0, len(queued))
		for _, q := range queued {
			out = append(out, q.Name)
		}
		return out
	}
	if got := names(); !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("受け付けの前 %v", got)
	}
	r.issue("r1", domain.StepIntake)
	if got := names(); !slices.Equal(got, []string{"b"}) {
		t.Errorf("受け付けの後 %v", got)
	}
	if len(inbox) != 2 || inbox[0].Name != "a" {
		t.Errorf("読んだ並びを書き換えた %v", inbox)
	}
}

func TestAStoppedViewIsRebuiltWhenTheInboxChanges(t *testing.T) {
	r := newRecord(t, 1)
	base := boardview.Snapshot{Entries: r.entries}
	var kept boardview.Reused
	first := kept.View(base, r.at)
	base.Inbox = []boardview.Queued{{Name: "a", At: int64(r.at) + 1}}
	if next := kept.View(base, r.at); next == first || len(next.Queued) != 1 {
		t.Fatalf("受け箱が増えたのに使い回した: %+v", next.Queued)
	}
}

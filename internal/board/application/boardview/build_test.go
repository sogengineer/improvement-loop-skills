//declscope:core

package boardview_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardview"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

const minute = domain.Instant(domain.Minute)

// WHY: 受け付けない行は読みの口が落とすので、試験の記録にも受け付ける行だけを積む
type record struct {
	t       failer
	at      domain.Instant
	rec     domain.Record
	entries []domain.Entry
}

type failer interface {
	Helper()
	Fatal(args ...any)
	Fatalf(format string, args ...any)
}

func newRecord(t failer, rounds int) *record {
	r := &record{t: t, at: minute, rec: domain.NewRecord()}
	r.add(domain.NewLoopStartedEntry(r.at, "go-2", "digest", rounds))
	return r
}

func (r *record) add(e domain.Entry) bool {
	next, err := r.rec.Apply(e)
	if err != nil {
		return false
	}
	r.rec, r.entries = next, append(r.entries, e)
	return true
}

func (r *record) stamp(lane string, token int64) domain.Stamp {
	round := 1
	if strings.HasPrefix(lane, "r2") {
		round = 2
	}
	return domain.NewStamp(r.at, round, lane, token)
}

func (r *record) runOf(lane string, id domain.StepID) domain.Run {
	parts := append(strings.Split(lane, "/"), "", "")
	return domain.NewRun(id, domain.NewTarget(parts[1], parts[2]), 1)
}

func (r *record) issue(lane string, id domain.StepID) bool {
	return r.add(domain.NewIssuedEntry(r.stamp(lane, r.rec.Lane(lane).Token()+1), r.runOf(lane, id), r.at+60*minute))
}

func (r *record) end(lane string, decision domain.GateDecision, out result.Step) bool {
	raw, err := json.Marshal(out)
	if err != nil {
		r.t.Fatal(err)
	}
	l := r.rec.Lane(lane)
	closes := l.Run().Step() == domain.StepPublish || l.Run().Step() == domain.StepRetro
	e, err := domain.NewJudgedEntry(r.stamp(lane, l.Token()), l.Run(), decision, closes, string(raw))
	if err != nil {
		r.t.Fatal(err)
	}
	return r.add(e)
}

func (r *record) run(lane string, id domain.StepID, minutes int, decision domain.GateDecision, out result.Step) {
	r.t.Helper()
	ok := r.issue(lane, id)
	r.at += domain.Instant(minutes) * minute
	if !ok || !r.end(lane, decision, out) {
		r.t.Fatalf("記録に積めない: %s %s", lane, id)
	}
}

func (r *record) intake(lane string, themes ...string) {
	reqs := make([]result.Request, 0, len(themes)+1)
	for _, name := range themes {
		reqs = append(reqs, result.Request{ID: name, Title: name, Source: "ai", Verdict: "adopt", Theme: name})
	}
	reqs = append(reqs, result.Request{ID: "later", Title: "後の話（docs/a.md）", Source: "ai", Verdict: "defer"})
	r.run(lane, domain.StepIntake, 1, domain.GatePass, result.Step{Intake: &result.Intake{Requests: reqs}})
}

func designResult(slices ...result.SlicePlan) result.Step {
	return result.Step{Design: &result.Design{Premises: []result.Premise{{Claim: "前提"}},
		Criteria: []result.Criterion{{ID: "c", Text: "条件", Verify: "test"}}, Slices: slices}}
}

func (r *record) view(s boardview.Snapshot) boardview.View {
	s.Entries = r.entries
	return boardview.Build(s, r.at)
}

func themeOf(t *testing.T, v boardview.View, name string) boardview.Theme {
	t.Helper()
	for _, th := range v.Themes {
		if th.Title == name {
			return th
		}
	}
	t.Fatalf("テーマ %s が無い: %+v", name, v.Themes)
	return boardview.Theme{}
}

func (r *record) detail(t *testing.T, lane string) boardview.ThemeDetail {
	t.Helper()
	d, ok := boardview.Detail(boardview.Snapshot{Entries: r.entries, Held: true}, r.at, lane, nil)
	if !ok {
		t.Fatalf("テーマ %s の中身が無い", lane)
	}
	return d
}

func pathText(d boardview.ThemeDetail) string {
	out := make([]string, 0, len(d.Path))
	for _, p := range d.Path {
		out = append(out, p.Step+":"+p.State+":"+string(rune('0'+p.Lap)))
	}
	return strings.Join(out, " ")
}

var one = result.SlicePlan{ID: "s1", Files: []string{"a"}}

// WHY: 見込みは公開を除く各ステップの見本が3件そろって初めて出る
func measured(t *testing.T) *record {
	r := newRecord(t, 1)
	r.intake("r1", "甲", "乙", "丙", "丁")
	for _, name := range []string{"甲", "乙", "丙"} {
		lane := "r1/" + name
		r.run(lane, domain.StepDesign, 9, domain.GatePass, designResult(one))
		r.run(lane+"/s1", domain.StepImplement, 6, domain.GatePass, result.Step{Implement: &result.Implement{Files: []string{"a"}}})
		r.run(lane, domain.StepCheck, 5, domain.GatePass, result.Step{})
		r.run(lane, domain.StepReview, 4, domain.GatePass, result.Step{Review: &result.Review{Findings: []result.Finding{{Text: "指摘"}}}})
		r.run(lane, domain.StepAccept, 3, domain.GatePass, result.Step{})
	}
	return r
}

func published(t *testing.T, names ...string) *record {
	r := measured(t)
	for i, name := range names {
		r.run("r1/"+name, domain.StepPublish, 8, domain.GatePass, result.Step{Publish: &result.Publish{Number: 7 + i, State: "draft"}})
	}
	return r
}

func TestRunningThemeHasThePathAndTheForecast(t *testing.T) {
	r := published(t, "甲", "乙", "丙")
	r.issue("r1/丁", domain.StepDesign)
	r.at += 2 * minute
	v := r.view(boardview.Snapshot{Held: true})
	th := themeOf(t, v, "丁")
	if th.State != "running" || th.Step != "design" || v.Runner.State != "working" || !v.Runner.CanHalt {
		t.Fatalf("実行中のテーマ: %+v %+v", th, v.Runner)
	}
	if got := pathText(r.detail(t, th.Lane)); got != "design:here:1 implement:ahead:1 check:ahead:1 review:ahead:1 accept:ahead:1 publish:ahead:1" {
		t.Fatal(got)
	}
	if want := int64(r.at + 33*minute); th.Forecast == nil || th.Forecast.At == nil || *th.Forecast.At != want {
		t.Fatalf("見込み: %+v", th.Forecast)
	}
	if v.Figures.MedianMinutes == nil || v.Deferred[0].Title != "後の話" || v.Deferred[0].Reconsider != "条件は書かれていません" {
		t.Fatalf("数字と見送り: %+v %+v", v.Figures, v.Deferred)
	}
}

func TestPublishedThemesAreOrderedSoThatOverlappingFilesWait(t *testing.T) {
	r := published(t, "甲", "乙", "丙")
	v := r.view(boardview.Snapshot{Held: true, PullBase: "https://github.com/o/n"})
	done := themeOf(t, v, "甲")
	review := r.detail(t, done.Lane).Handoffs[3].Sent
	if done.State != "awaiting_merge" || done.Forecast != nil || *done.PRs[0].URL != "https://github.com/o/n/pull/7" || review[0].Items[0] != "指摘" {
		t.Fatalf("マージ待ち: %+v %+v", done, done.PRs)
	}
	orders := make([]int, 0, 3)
	for _, name := range []string{"甲", "乙", "丙"} {
		orders = append(orders, *themeOf(t, v, name).PRs[0].Order)
	}
	if !reflect.DeepEqual(orders, []int{1, 2, 3}) || !reflect.DeepEqual(themeOf(t, v, "丙").PRs[0].After, []int{7, 8}) {
		t.Fatalf("同じファイルの PR は後回し: %v %v", orders, themeOf(t, v, "丙").PRs[0].After)
	}
}

func TestFewSamplesLeaveTheForecastOpen(t *testing.T) {
	r := newRecord(t, 1)
	r.intake("r1", "甲")
	v := r.view(boardview.Snapshot{Held: true})
	th := themeOf(t, v, "甲")
	d := r.detail(t, th.Lane)
	if th.State != "waiting" || th.Forecast != nil || v.Steps[1].Minutes != nil || d.Criteria != nil || d.Path[0].State != "here" {
		t.Fatalf("見本が足りないテーマ: %+v %+v", th, d)
	}
}

func TestSlicesMultiplyTheImplementTimeByTheLongestChain(t *testing.T) {
	r := published(t, "甲", "乙", "丙")
	r.run("r1/丁", domain.StepDesign, 9, domain.GatePass, designResult(one, result.SlicePlan{ID: "s2", Needs: []string{"s1"}, Files: []string{"b"}}))
	th := themeOf(t, r.view(boardview.Snapshot{Held: true}), "丁")
	if th.Forecast == nil || th.Forecast.Minutes == nil || *th.Forecast.Minutes != 2*6+5+4+3+8 {
		t.Fatalf("見込み: %+v", th.Forecast)
	}
}

func TestGoingBackStartsASecondLap(t *testing.T) {
	r := measured(t)
	r.run("r1/甲", domain.StepPublish, 8, domain.GateBack, result.Step{Publish: &result.Publish{Refused: "x"}})
	r.issue("r1/甲", domain.StepImplement)
	th := themeOf(t, r.view(boardview.Snapshot{Held: true}), "甲")
	path := pathText(r.detail(t, th.Lane))
	if th.Lap != 2 || th.Step != "implement" || !strings.HasSuffix(path, "publish:done:1 implement:here:2 check:ahead:2 review:ahead:2 accept:ahead:2 publish:ahead:2") {
		t.Fatalf("2回目: %d %s", th.Lap, path)
	}
}

func TestAThemeWaitingForItsRunningSliceBeforeTheRedesignIsShownAsRunning(t *testing.T) {
	r := newRecord(t, 1)
	r.intake("r1", "甲")
	r.run("r1/甲", domain.StepDesign, 1, domain.GatePass, designResult(one, result.SlicePlan{ID: "s2", Files: []string{"b"}}))
	r.issue("r1/甲/s2", domain.StepImplement)
	r.run("r1/甲/s1", domain.StepImplement, 1, domain.GateBack, result.Step{Implement: &result.Implement{Defect: "c も直す"}})
	v := r.view(boardview.Snapshot{Held: true})
	if th := themeOf(t, v, "甲"); th.State != "running" || th.Step != "implement" || v.Turns != 0 || v.Runner.State != "working" {
		t.Fatalf("待っている間: %+v %+v", th, v.Runner)
	}
	r.end("r1/甲/s2", domain.GatePass, result.Step{Implement: &result.Implement{Files: []string{"b"}}})
	if th := themeOf(t, r.view(boardview.Snapshot{Held: true}), "甲"); th.State != "waiting" || th.Step != "design" || th.Lap != 2 {
		t.Fatalf("待ち終わった後: %+v", th)
	}
}

func TestQuestionAndAnswer(t *testing.T) {
	r := newRecord(t, 1)
	r.intake("r1", "甲")
	q := result.Question{ID: "q1", Title: "どうする", Choices: []result.Choice{{ID: "a", Label: "進む"}}, Recommended: "a"}
	r.run("r1/甲", domain.StepDesign, 1, domain.GateAsk, result.Step{Questions: []result.Question{q}})
	v := r.view(boardview.Snapshot{Held: true})
	th := themeOf(t, v, "甲")
	if th.State != "asking" || v.Turns != 1 || th.Turns[0].Question.Quit != "theme" || th.Turns[0].Question.Choices[0].Name != "進む" {
		t.Fatalf("問い: %+v", th)
	}
	r.add(domain.NewAnsweredEntry(r.stamp("r1/甲", 0), `{"question":"q1","choice":"a"}`))
	th = themeOf(t, r.view(boardview.Snapshot{Held: true}), "甲")
	if th.State != "received" || th.Received == nil || th.Received.Kind != "answer" || len(th.Turns) != 0 {
		t.Fatalf("受け付けた: %+v", th)
	}
}

func TestMainMergeEscalationKeepsTheThemeAtPublish(t *testing.T) {
	r := measured(t)
	r.run("r1/甲", domain.StepPublish, 8, domain.GatePass, result.Step{Publish: &result.Publish{Number: 7, State: "open"}})
	r.run("r1/甲/main-1", domain.StepPublish, 1, domain.GateRedo, result.Step{Publish: &result.Publish{Number: 7, State: "open"}})
	r.add(domain.NewEscalatedEntry(r.stamp("r1/甲/main-1", 0), domain.LimitReached, domain.ReplyRecorded, 0))
	th := themeOf(t, r.view(boardview.Snapshot{Held: true}), "甲")
	if th.State != "escalated" || th.Step != "publish" || th.PRs[0].Checks != "failed" || strings.Contains(pathText(r.detail(t, th.Lane)), "here") {
		t.Fatalf("取り込みのエスカレーション: %+v %+v", th, th.PRs)
	}
	got := th.Turns[0].Escalation
	if got.Quit != "merge" || got.Title != "PR の検査が落ちて、進めません" || !strings.Contains(got.Retry, "PR を直して") {
		t.Fatalf("draft を外した PR: %+v", got)
	}
}

func TestAbandonedReasons(t *testing.T) {
	r := newRecord(t, 1)
	r.intake("r1", "甲", "乙", "丙")
	missed := designResult(one)
	missed.Design.Premises[0].Miss = "purpose"
	r.run("r1/甲", domain.StepDesign, 1, domain.GateAbandon, missed)
	r.run("r1/乙", domain.StepDesign, 1, domain.GateAsk, result.Step{})
	r.add(domain.NewInstructionEntry(r.stamp("r1/乙", 0), domain.Abandon))
	r.run("r1/丙", domain.StepPublish, 1, domain.GatePass, result.Step{Publish: &result.Publish{Number: 1, State: "closed"}})
	v := r.view(boardview.Snapshot{Held: true})
	for name, want := range map[string]string{"甲": "調べると、要求の前提がコードと違っていた: 前提", "乙": "あなたが「このテーマをやめる」を選んだ",
		"丙": "PR がマージされずに閉じられた"} {
		th := themeOf(t, v, name)
		if th.State != "abandoned" || th.AbandonedWhy == nil || *th.AbandonedWhy != want {
			t.Fatalf("%s: %s %v", name, th.State, th.AbandonedWhy)
		}
	}
}

func TestEarlierRoundKeepsOnlyThemesWithAnOpenPR(t *testing.T) {
	r := newRecord(t, 2)
	r.intake("r1", "開いた", "済んだ")
	r.run("r1/開いた", domain.StepPublish, 1, domain.GatePass, result.Step{Publish: &result.Publish{State: "open"}})
	r.run("r1/済んだ", domain.StepPublish, 1, domain.GatePass, result.Step{Publish: &result.Publish{State: "merged"}})
	r.run("r1", domain.StepRetro, 1, domain.GatePass, result.Step{})
	r.intake("r2", "次")
	v := r.view(boardview.Snapshot{Held: true})
	if v.Round.Number != 2 || v.Round.Phase != "themes" || len(v.Themes) != 2 || v.Themes[0].Title != "開いた" {
		t.Fatalf("前の周: %+v %+v", v.Round, v.Themes)
	}
}

func TestRunnerStates(t *testing.T) {
	r := newRecord(t, 1)
	v := r.view(boardview.Snapshot{})
	if v.Runner.State != "down" || !v.Runner.CanResume || v.Turns != 1 || v.Round.Phase != "intake" || v.Runner.SignalAt == nil {
		t.Fatalf("落ちた: %+v", v.Runner)
	}
	r.issue("r1", domain.StepIntake)
	if v = r.view(boardview.Snapshot{Held: true}); v.Round.Since == nil || v.Runner.Running != 1 {
		t.Fatalf("受け付け中: %+v", v.Round)
	}
	wake := r.at + 30*minute
	r.add(domain.NewDeferredEntry(r.stamp("r1", 1), r.runOf("r1", domain.StepIntake), domain.UsageLimit, wake))
	if v = r.view(boardview.Snapshot{Held: true}); v.Runner.State != "limited" || *v.Runner.ResumeAt != int64(wake) {
		t.Fatalf("上限: %+v", v.Runner)
	}
	r.add(domain.NewInstructionEntry(r.stamp("", 0), domain.Halt))
	if v = r.view(boardview.Snapshot{Held: true}); v.Runner.State != "stopping" || v.Runner.CanHalt || v.Runner.CanResume {
		t.Fatalf("止めている: %+v", v.Runner)
	}
	if v = r.view(boardview.Snapshot{}); v.Runner.State != "halted" || !v.Runner.CanResume {
		t.Fatalf("止めた: %+v", v.Runner)
	}
	r.add(domain.NewBootedEntry(r.at, true))
	r.add(domain.NewEscalatedEntry(r.stamp("", 0), domain.RestartBurst, "", 0))
	if v = r.view(boardview.Snapshot{Held: true}); v.Runner.State != "stalled" || v.Runner.Why == nil {
		t.Fatalf("ループ全体: %+v", v.Runner)
	}
}

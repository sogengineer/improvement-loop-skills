//declscope:core

package boardhttp

import (
	"encoding/json"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardview"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/engine"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/templates"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

const minute = domain.Instant(domain.Minute)

// WHY: 依頼文は起こした時の記録から作るので、起こすたびに本物の組み立てで残す
type briefed struct {
	t        *testing.T
	at       domain.Instant
	rec      domain.Record
	entries  []domain.Entry
	stations []briefedStation
}

type briefedStation struct {
	step   domain.StepID
	briefs string
}

func (b *briefed) add(entries ...domain.Entry) {
	b.t.Helper()
	for _, e := range entries {
		next, err := b.rec.Apply(e)
		if err != nil {
			b.t.Fatal(err)
		}
		b.rec, b.entries = next, append(b.entries, e)
	}
}

func (b *briefed) stamp(lane string, token int64) domain.Stamp {
	return domain.NewStamp(b.at, 1, lane, token)
}

func (b *briefed) run(lane string, id domain.StepID) domain.Run {
	parts := append(strings.Split(lane, "/"), "", "")
	return domain.NewRun(id, domain.NewTarget(parts[1], parts[2]), 1)
}

func (b *briefed) start(lane string, id domain.StepID) {
	b.t.Helper()
	b.add(domain.NewIssuedEntry(b.stamp(lane, b.rec.Lane(lane).Token()+1), b.run(lane, id), b.at+60*minute))
	run := b.run(lane, id)
	o := shape.Order{Loop: "/loop", Round: 1, Lane: lane, Step: id, Theme: run.Target().Theme(), Slice: run.Target().Slice(), Attempt: 1}
	text := ""
	if id != domain.StepCheck && id != domain.StepIntake {
		var err error
		if text, err = engine.NewBriefs(templates.New(), "/requests").Render(id, wrap.BriefInputs{Order: o, Entries: b.entries}); err != nil {
			b.t.Fatal(err)
		}
	}
	if n := len(b.stations); id != domain.StepIntake && (n == 0 || b.stations[n-1].step != id) {
		b.stations = append(b.stations, briefedStation{step: id})
	}
	if id != domain.StepIntake {
		b.stations[len(b.stations)-1].briefs += text
	}
	b.at += minute
}

func (b *briefed) finish(lane string, decision domain.GateDecision, out result.Step) {
	b.t.Helper()
	l := b.rec.Lane(lane)
	if l.Run().Step() == domain.StepCheck && out.Check != nil {
		b.add(domain.NewCheckRanEntry(b.stamp(lane, l.Token()), "go", out.Check.Tree, out.Check.Passed, 1, ""))
	}
	raw, err := json.Marshal(out)
	if err != nil {
		b.t.Fatal(err)
	}
	e, err := domain.NewJudgedEntry(b.stamp(lane, l.Token()), l.Run(), decision, l.Run().Step() == domain.StepPublish, string(raw))
	if err != nil {
		b.t.Fatal(err)
	}
	b.add(e)
}

func (b *briefed) step(lane string, id domain.StepID, decision domain.GateDecision, out result.Step) {
	b.t.Helper()
	b.start(lane, id)
	b.finish(lane, decision, out)
}

func (b *briefed) detail(subjects func([]string) map[string]string) boardview.ThemeDetail {
	b.t.Helper()
	d, ok := boardview.Detail(boardview.Snapshot{Entries: b.entries, Held: true}, b.at, "r1/甲", subjects)
	if !ok {
		b.t.Fatal("テーマの中身が無い")
	}
	return d
}

func checkOut(passed bool, failures string) result.Step {
	return result.Step{Check: &result.Check{Tree: "T1", Passed: passed, Failures: failures}}
}

func implementOut(notes string, replies ...result.FindingReply) result.Step {
	return result.Step{Implement: &result.Implement{Commits: []string{"c" + notes}, Files: []string{notes}, Merged: true,
		Handoff: result.Handoff{Notes: notes}, Replies: replies}}
}

func refusedOut(refused string) result.Step {
	return result.Step{Publish: &result.Publish{Number: 7, State: "draft", Refused: refused}}
}

const pullText = "## 見出し\n\n- 一つ目の箇条\n- 二つ目の箇条\n- 三つ目の箇条\n"

// WHY: 戻る理由と答えともう一度を1本の記録に通し、駅ごとの依頼文と突き合わせる
func journey(t *testing.T) *briefed {
	b := &briefed{t: t, at: minute, rec: domain.NewRecord()}
	b.add(domain.NewLoopStartedEntry(b.at, "go-2", "digest", 1))
	b.step("r1", domain.StepIntake, domain.GatePass, result.Step{Intake: &result.Intake{Requests: []result.Request{
		{ID: "a", Title: "字を読み取る", Source: "human", Verdict: "adopt", Theme: "甲", Why: "読み落とすから"}}}})
	ask := result.Question{ID: "q1", Title: "どこまで直すか", Choices: []result.Choice{{ID: "all", Label: "全部直す", Effect: "時間がかかる"}}}
	b.step("r1/甲", domain.StepDesign, domain.GateAsk, result.Step{Questions: []result.Question{ask}})
	b.add(domain.NewAnsweredEntry(b.stamp("r1/甲", 0), `{"question":"q1","choice":"all","text":"急がない"}`))
	b.step("r1/甲", domain.StepDesign, domain.GatePass, result.Step{Design: &result.Design{
		Premises: []result.Premise{{Claim: "今は読み取れない"}},
		Criteria: []result.Criterion{{ID: "c1", Text: "字を読み取れる", Verify: "t"}, {ID: "c2", Text: "止まらない", Verify: "t"}},
		Slices:   []result.SlicePlan{{ID: "s1", Title: "読み取る所"}, {ID: "s2", Title: "出す所"}}}})
	b.start("r1/甲/s1", domain.StepImplement)
	b.start("r1/甲/s2", domain.StepImplement)
	b.finish("r1/甲/s1", domain.GatePass, implementOut("一"))
	b.add(domain.NewDeferredEntry(b.stamp("r1/甲/s2", 1), b.run("r1/甲/s2", domain.StepImplement), domain.UsageLimit, b.at+minute))
	b.add(domain.NewWokeEntry(b.stamp("r1/甲/s2", 0)))
	b.step("r1/甲/s2", domain.StepImplement, domain.GatePass, implementOut("二"))
	b.step("r1/甲", domain.StepCheck, domain.GateBack, checkOut(false, "go: 落ちた\n× 保存できない\n× 保存できない"))
	b.step("r1/甲", domain.StepImplement, domain.GatePass, implementOut("三"))
	b.step("r1/甲", domain.StepCheck, domain.GatePass, checkOut(true, ""))
	b.step("r1/甲", domain.StepReview, domain.GateBack, result.Step{Review: &result.Review{Findings: []result.Finding{
		{ID: "f1", Severity: "high", Text: "二重に保存する"}, {ID: "f2", Severity: "medium", Text: "空で落ちる"}, {ID: "f3", Severity: "low", Text: "名が長い"}}}})
	b.step("r1/甲", domain.StepImplement, domain.GatePass, implementOut("四", result.FindingReply{Finding: "f1", Action: "fixed"},
		result.FindingReply{Finding: "f2", Action: "rebutted", Evidence: "起きない"}))
	b.step("r1/甲", domain.StepCheck, domain.GatePass, checkOut(true, ""))
	b.start("r1/甲", domain.StepReview)
	b.add(domain.NewReapedEntry(b.stamp("r1/甲", b.rec.Lane("r1/甲").Token()), b.run("r1/甲", domain.StepReview), domain.NoReply, false),
		domain.NewEscalatedEntry(b.stamp("r1/甲", 0), domain.LimitReached, domain.NoReply, 0),
		domain.NewInstructionEntry(b.stamp("r1/甲", 0), domain.Retry).WithNote("落ち着いて読む"))
	b.step("r1/甲", domain.StepReview, domain.GatePass, result.Step{Review: &result.Review{}})
	verdicts := func(second string) result.Step {
		return result.Step{Accept: &result.Accept{PullBodyText: pullText, Criteria: []result.CriterionVerdict{
			{ID: "c1", Verdict: "met", Evidence: "e"}, {ID: "c2", Verdict: second, Evidence: "e"}}}}
	}
	fixed := func(notes string, reviewed bool) {
		b.step("r1/甲", domain.StepImplement, domain.GatePass, implementOut(notes))
		b.step("r1/甲", domain.StepCheck, domain.GatePass, checkOut(true, ""))
		if reviewed {
			b.step("r1/甲", domain.StepReview, domain.GatePass, result.Step{Review: &result.Review{}})
			b.step("r1/甲", domain.StepAccept, domain.GatePass, verdicts("met"))
		}
	}
	b.step("r1/甲", domain.StepAccept, domain.GateBack, verdicts("unmet"))
	fixed("五", true)
	b.step("r1/甲", domain.StepPublish, domain.GateBack, refusedOut(wrap.CIRefusal+"check\n[check]\nFAIL 保存の試験"))
	fixed("六", true)
	b.step("r1/甲", domain.StepPublish, domain.GateBack, refusedOut(wrap.PrePublishRefusal+"go: 落ちた"))
	fixed("七", false)
	b.step("r1/甲", domain.StepPublish, domain.GateBack, refusedOut(wrap.ConflictRefusal+"保存"))
	fixed("八", false)
	// WHY: 要件の誤りは設計からやり直すので、次の設計は戻した実装の受け渡しを受け取る
	defect := implementOut("要件が食い違う")
	defect.Implement.Defect = "条件どうしがぶつかる"
	b.step("r1/甲", domain.StepImplement, domain.GateBack, defect)
	b.step("r1/甲", domain.StepDesign, domain.GatePass, result.Step{Design: &result.Design{
		Criteria: []result.Criterion{{ID: "c1", Text: "字を読み取れる", Verify: "t"}, {ID: "c2", Text: "止まらない", Verify: "t"}}}})
	fixed("九", false)
	b.step("r1/甲", domain.StepPublish, domain.GateRedo, refusedOut(""))
	b.step("r1/甲", domain.StepCheck, domain.GatePass, checkOut(true, ""))
	b.step("r1/甲", domain.StepPublish, domain.GatePass, result.Step{Publish: &result.Publish{Number: 7, State: "draft"}})
	return b
}

// WHY: 設計の依頼文は答えを記号で渡すので、画面の言葉でなく記号で突き合わせる
func wantInBrief(step domain.StepID, g boardview.Group, item string) []string {
	if g.Kind != "answer" {
		return []string{item}
	}
	if step == domain.StepDesign {
		return []string{"- q1: all（急がない）"}
	}
	return strings.Split(item, "。補足: ")
}

func TestEveryReceivedItemIsInTheBriefOfThatStep(t *testing.T) {
	b := journey(t)
	d := b.detail(nil)
	if len(d.Handoffs) != len(b.stations) {
		t.Fatalf("駅 %d と受け渡し %d", len(b.stations), len(d.Handoffs))
	}
	kinds := map[string]bool{}
	for i, h := range d.Handoffs {
		for _, g := range h.Received {
			kinds[g.Kind] = true
			if g.Kind == "checks" || g.Kind == "changes" {
				continue
			}
			for _, item := range g.Items {
				for _, want := range wantInBrief(b.stations[i].step, g, item) {
					if !strings.Contains(b.stations[i].briefs, want) {
						t.Errorf("%d 番（%s）の %s %q が依頼文に無い:\n%s", i, b.stations[i].step, g.Kind, want, b.stations[i].briefs)
					}
				}
			}
		}
	}
	for _, kind := range []string{"request", "answer", "instruction", "fix", "criteria", "slices", "notes", "changes", "checks", "left", "pull_body"} {
		if !kinds[kind] {
			t.Errorf("受け取ったものに %s が一度も出ない", kind)
		}
	}
}

func TestTheRedoneDesignReceivesTheNotesAndAcceptTheRebuttedFinding(t *testing.T) {
	d := journey(t).detail(nil)
	var designs, accepts []boardview.Handoff
	for i, h := range d.Handoffs {
		switch d.Path[i].Step {
		case string(domain.StepDesign):
			designs = append(designs, h)
		case string(domain.StepAccept):
			accepts = append(accepts, h)
		}
	}
	if len(designs) != 2 || !reflect.DeepEqual(shown(designs[1], "notes"), []string{"要件が食い違う"}) {
		t.Fatalf("設計のやり直しが受け取るメモ: %+v", designs)
	}
	want := []string{"空で落ちる（実装はこの指摘を退けた。理由: 起きない）"}
	if len(accepts) == 0 || !reflect.DeepEqual(shown(accepts[0], "left"), want) {
		t.Fatalf("受け入れが受け取る残した指摘: %+v", accepts)
	}
}

func shown(h boardview.Handoff, kind string) []string {
	for _, g := range append(append([]boardview.Group{}, h.Received...), h.Sent...) {
		if g.Kind == kind {
			return g.Items
		}
	}
	return nil
}

func TestEveryKindOfReturnIsNamed(t *testing.T) {
	d := journey(t).detail(nil)
	var backs []string
	for _, h := range d.Handoffs {
		if h.End != nil && *h.End == "back" && h.Back != nil {
			backs = append(backs, h.Back.Kind+" "+strconv.Itoa(h.Back.Count))
		}
	}
	want := []string{"check 0", "findings 2", "criteria 1", "ci 0", "precheck 0", "conflict 0", "publish 0"}
	if !reflect.DeepEqual(backs, want) {
		t.Fatalf("戻した理由 %v", backs)
	}
	if !reflect.DeepEqual(d.Why, []string{"読み落とすから"}) || len(d.Criteria) != 2 {
		t.Fatalf("なぜと条件: %v %v", d.Why, d.Criteria)
	}
}

func TestSlicesOfOneStationAreMerged(t *testing.T) {
	d := journey(t).detail(func(hashes []string) map[string]string {
		out := map[string]string{}
		for _, h := range hashes {
			out[h] = strings.TrimPrefix(h, "c") + "番目を直す"
		}
		return out
	})
	h := d.Handoffs[1]
	if *h.Did.Count != 2 || !reflect.DeepEqual(h.Did.Commits, []string{"一番目を直す", "二番目を直す"}) ||
		!reflect.DeepEqual(h.Did.Again, []boardview.Again{{Why: "usage_limit", Count: 1}}) || h.End == nil || *h.End != "pass" {
		t.Fatalf("2本の実装: %+v", h)
	}
	if !reflect.DeepEqual(shown(h, "slices"), []string{"読み取る所", "出す所"}) || h.Who.Kind != "agent" {
		t.Fatalf("受け取ったスライス: %+v", h)
	}
}

func TestRepliesAndSentItemsFollowTheReply(t *testing.T) {
	d := journey(t).detail(nil)
	review, fix := d.Handoffs[3], d.Handoffs[6]
	for kind, want := range map[string]string{"severe": "二重に保存する", "findings": "空で落ちる", "minor": "名が長い"} {
		if got := shown(d.Handoffs[5], kind); !reflect.DeepEqual(got, []string{want}) {
			t.Errorf("レビューの %s %v", kind, got)
		}
	}
	if got := shown(review, "fix"); !reflect.DeepEqual(got, []string{"× 保存できない"}) {
		t.Errorf("検査の直し %v", got)
	}
	if !reflect.DeepEqual(shown(fix, "fixed"), []string{"二重に保存する"}) || !reflect.DeepEqual(shown(fix, "rebutted"), []string{"空で落ちる"}) {
		t.Errorf("指摘への返事 %+v", fix.Sent)
	}
	last := d.Handoffs[len(d.Handoffs)-1]
	if last.Did.Count != nil || last.Who.Kind != "engine" || last.Sent[0].Kind != "pull" || last.End == nil || *last.End != "pass" {
		t.Errorf("公開 %+v", last)
	}
}

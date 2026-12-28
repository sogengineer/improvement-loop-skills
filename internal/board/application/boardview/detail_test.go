//declscope:core

package boardview_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardview"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/engine"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func TestAnotherThemesWordsNeverCrossOver(t *testing.T) {
	r := newRecord(t, 1)
	r.intake("r1", "甲", "乙")
	for _, name := range []string{"甲", "乙"} {
		lane := "r1/" + name
		r.run(lane, domain.StepDesign, 1, domain.GateAsk, result.Step{Questions: []result.Question{{ID: "q", Title: name + "の問い",
			Choices: []result.Choice{{ID: "a", Label: name + "の案"}}}}})
		r.add(domain.NewAnsweredEntry(r.stamp(lane, 0), `{"question":"q","choice":"a","text":""}`))
		r.run(lane, domain.StepDesign, 1, domain.GatePass, designResult(one))
		r.run(lane+"/s1", domain.StepImplement, 1, domain.GatePass, result.Step{Implement: &result.Implement{Commits: []string{name},
			Files: []string{"a"}, Handoff: result.Handoff{Notes: name + "のメモ"}}})
	}
	for _, h := range r.detail(t, "r1/甲").Handoffs {
		for _, g := range append(append([]boardview.Group{}, h.Received...), h.Sent...) {
			if text := strings.Join(g.Items, " "); strings.Contains(text, "乙") {
				t.Errorf("別のテーマの字 %s: %s", g.Kind, text)
			}
		}
	}
}

// WHY: 独立の席の記録のモデルは設定の値なので、そのまま出すと動いていないモデルの名になる
func TestAReviewNamesTheCommandThatRanAndTheFallbackModel(t *testing.T) {
	const lane = "r1/甲"
	r := newRecord(t, 1)
	r.intake("r1", "甲")
	run := r.runOf(lane, domain.StepReview)
	for _, e := range []domain.Entry{
		domain.NewIssuedEntry(r.stamp(lane, 1), run, r.at+60*minute).WithSeat("fable", engine.SeatIndependent),
		domain.NewDeferredEntry(r.stamp(lane, 1), run, domain.UsageLimit, r.at+minute),
		domain.NewWokeEntry(r.stamp(lane, 0)),
		domain.NewIssuedEntry(r.stamp(lane, 2), run, r.at+60*minute).WithSeat("fable", engine.SeatFallback),
	} {
		if !r.add(e) {
			t.Fatalf("記録に積めない: %s", e.Kind())
		}
	}
	for reviewer, want := range map[string][]string{"codex": {"Codex", "Fable"}, "": {"Fable"}} {
		d, ok := boardview.Detail(boardview.Snapshot{Entries: r.entries, Held: true, Reviewer: reviewer}, r.at, lane, nil)
		if !ok || !reflect.DeepEqual(d.Handoffs[0].Who, boardview.Who{Kind: "independent", Models: want}) {
			t.Errorf("レビューの名（コマンド %q）: %+v", reviewer, d.Handoffs)
		}
	}
}

func TestFailedLinesAreCutToFive(t *testing.T) {
	r := newRecord(t, 1)
	r.intake("r1", "甲")
	lines := "go: 落ちた\n" + "× 一\n× 一\n× 二\n× 三\n× 四\n× 五\n× 六\n× 七"
	r.run("r1/甲", domain.StepCheck, 1, domain.GateBack, result.Step{Check: &result.Check{Tree: "T1", Failures: lines}})
	h := r.detail(t, "r1/甲").Handoffs[0]
	if len(h.Sent) != 1 || h.Sent[0].Count != 5 || h.Sent[0].More != 2 || h.Sent[0].Items[0] != "× 一" {
		t.Fatalf("落ちた行: %+v", h.Sent)
	}
}

func TestAnEmptyOrUnstartedStationHoldsNothing(t *testing.T) {
	if _, ok := boardview.Detail(boardview.Snapshot{}, minute, "r1/甲", nil); ok {
		t.Fatal("空の記録にテーマがある")
	}
	r := newRecord(t, 1)
	r.intake("r1", "甲")
	d := r.detail(t, "r1/甲")
	want := boardview.Handoff{Who: boardview.Who{Kind: "agent", Models: []string{}}, Received: []boardview.Group{},
		Did: boardview.Did{Commits: []string{}, Again: []boardview.Again{}}, Sent: []boardview.Group{}}
	if d.Criteria != nil || len(d.Handoffs) != 1 || !reflect.DeepEqual(d.Handoffs[0], want) {
		t.Fatalf("始まる前: %+v", d)
	}
	r.issue("r1/甲", domain.StepDesign)
	stopped, err := domain.NewJudgedEntry(r.stamp("r1/甲", 1), r.runOf("r1/甲", domain.StepDesign), domain.GateAsk, false,
		`{"questions":[{"id":"q","title":"空きを作るか"}]}`)
	if err != nil {
		t.Fatal(err)
	}
	r.add(stopped.WithUsage(domain.NewMissingUsage(domain.NotStartedUsage)))
	h := r.detail(t, "r1/甲").Handoffs[0]
	if len(h.Received) != 0 || h.Did.Count != nil || h.End == nil || *h.End != "ask" || h.Sent[0].Items[0] != "空きを作るか" {
		t.Fatalf("起こす前の問い: %+v", h)
	}
}

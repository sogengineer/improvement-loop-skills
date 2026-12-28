//declscope:namespace hunt

package step_test

import (
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/progress"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/step"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func TestMergeLaneFollowsAfterTheLastRound(t *testing.T) {
	h := newHuntLoop(t)
	h.start(huntSlice("a"))
	h.slice("a", domain.GatePass)
	h.pass(domain.StepCheck, step.NewCheckFacts(true, "w1"), "w1")
	h.pass(domain.StepReview, step.NewReviewFacts(0, 0), "")
	h.pass(domain.StepAccept, step.NewAcceptFacts([]string{"c1"}, 0), "")
	h.run("r1/t", domain.StepPublish, step.NewPublishFacts("draft", true, "w1", "", false), progress.NewPublishReading("w1", "m1", "draft"), "")
	h.main = "m1"
	h.run("r1", domain.StepRetro, step.NewRetroFacts(true), progress.Reading{}, "")
	p := h.fold()
	if !p.Settled() || len(p.Following()) != 1 || p.Following()[0].Lane() != "r1/t" {
		t.Fatalf("全周の後に開いた PR を追っていない: settled=%v following=%d", p.Settled(), len(p.Following()))
	}
	if got := step.Next(p, h.lanes); len(got) != 0 {
		t.Fatalf("main が動いていないのに起こす: %v", got[0].Lane())
	}
	h.main = "m2"
	h.run("r1/t/main-1", domain.StepPublish, step.NewPublishFacts("draft", true, "w1", "", false), progress.NewPublishReading("w1", "m2", "draft"), "")
	if _, ok := h.find("r1/t/main-2", domain.StepPublish); ok {
		t.Fatal("取り込み済みの main で、また取り込みを起こす")
	}
	h.pulled = map[string]string{"r1/t": "merged"}
	h.run("r1/t/main-2", domain.StepPublish, step.NewPublishFacts("merged", true, "w1", "", false), progress.NewPublishReading("w1", "m2", "merged"), "")
	if p := h.fold(); len(p.Following()) != 0 || len(step.Next(p, h.lanes)) != 0 {
		t.Fatalf("マージ済みの PR をまだ追う: following=%d", len(p.Following()))
	}
}

func TestPulledOpenStateDoesNotStartAMerge(t *testing.T) {
	h := newHuntLoop(t)
	h.start(huntSlice("a"))
	h.slice("a", domain.GatePass)
	h.pass(domain.StepCheck, step.NewCheckFacts(true, "w1"), "w1")
	h.pass(domain.StepReview, step.NewReviewFacts(0, 0), "")
	h.pass(domain.StepAccept, step.NewAcceptFacts([]string{"c1"}, 0), "")
	h.run("r1/t", domain.StepPublish, step.NewPublishFacts("draft", true, "w1", "", false), progress.NewPublishReading("w1", "m1", "draft"), "")
	h.main, h.pulled = "m1", map[string]string{"r1/t": "open"}
	if h.fold().Settled() {
		t.Fatal("振り返りの前に全周が閉じたとみなす")
	}
	for _, s := range step.Next(h.fold(), h.lanes) {
		if domain.ThemeMainLane(s.Lane()) {
			t.Fatalf("開いたままの PR へ取り込みを起こす: %s", s.Lane())
		}
	}
}

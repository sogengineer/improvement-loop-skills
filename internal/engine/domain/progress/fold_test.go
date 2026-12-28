package progress_test

import (
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/progress"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func foldJudged(lane string, run domain.Run, d domain.GateDecision) domain.Entry {
	e, err := domain.NewJudgedEntry(domain.NewStamp(1, 1, lane, 1), run, d, false, "{}")
	if err != nil {
		panic(err)
	}
	return e
}

func foldThemeStep(id domain.StepID) domain.Run {
	return domain.NewRun(id, domain.NewTarget("t", ""), 1)
}

func TestFoldWithoutReaderKeepsThemeSteps(t *testing.T) {
	p := progress.FoldWith([]domain.Entry{
		domain.NewLoopStartedEntry(1, "test", "digest", 2),
		foldJudged("r1/t", foldThemeStep(domain.StepDesign), domain.GatePass),
		foldJudged("r1/t", foldThemeStep(domain.StepReview), domain.GatePass),
		foldJudged("r1/t", foldThemeStep(domain.StepAccept), domain.GateBack),
	}, nil)
	th, ok := p.Theme(1, "t")
	if !ok || p.Rounds() != 2 {
		t.Fatalf("テーマか周の数が無い: %v %d", ok, p.Rounds())
	}
	if !th.Designed() || !th.Passed(domain.StepReview) || th.Passed(domain.StepAccept) || th.Fix() != domain.StepAccept {
		t.Fatalf("受け入れから戻した後: 設計 %v レビュー %v 受け入れ %v 直し %q", th.Designed(), th.Passed(domain.StepReview),
			th.Passed(domain.StepAccept), th.Fix())
	}
	if got := p.Lane("r1/t").Attempts(domain.StepAccept); got != 1 {
		t.Fatalf("戻すは試行を1回使う: %d", got)
	}
}

func TestFoldInstructionsAndAnswers(t *testing.T) {
	stamp := domain.NewStamp(2, 1, "r1/t", 0)
	p := progress.FoldWith([]domain.Entry{
		foldJudged("r1/t", foldThemeStep(domain.StepDesign), domain.GateRedo),
		domain.NewInstructionEntry(stamp, domain.Retry),
		foldJudged("r1/t", foldThemeStep(domain.StepDesign), domain.GateAsk),
		domain.NewAnsweredEntry(stamp, "{}"),
	}, nil)
	if l := p.Lane("r1/t"); l.Attempts(domain.StepDesign) != 0 || l.Asking() {
		t.Fatalf("もう一度と答えの後: 試行 %d 答え待ち %v", l.Attempts(domain.StepDesign), l.Asking())
	}
	p = progress.FoldWith([]domain.Entry{
		foldJudged("r1/t/a", domain.NewRun(domain.StepImplement, domain.NewTarget("t", "a"), 1), domain.GateRedo),
		domain.NewInstructionEntry(domain.NewStamp(2, 1, "r1/t/a", 0), domain.Abandon),
	}, nil)
	if th, _ := p.Theme(1, "t"); !th.Closed() || !p.Lane("r1/t/a").Closed() {
		t.Fatal("スライスのレーンをやめたのに、テーマかレーンが閉じていない")
	}
}

func TestFoldPublishTreeMovesCheck(t *testing.T) {
	check := domain.NewCheckRanEntry(domain.NewStamp(1, 1, "r1/t", 1), "go", "w1", true, 1, "")
	entries := []domain.Entry{
		foldJudged("r1/t/a", domain.NewRun(domain.StepImplement, domain.NewTarget("t", "a"), 1), domain.GatePass),
		check,
		foldJudged("r1/t", foldThemeStep(domain.StepCheck), domain.GatePass),
		foldJudged("r1/t", foldThemeStep(domain.StepPublish), domain.GateRedo),
	}
	for tree, moved := range map[string]bool{"w1": false, "w2": true} {
		p := progress.FoldWith(entries, func(domain.Entry) progress.Reading { return progress.NewTreeReading(tree) })
		th, _ := p.Theme(1, "t")
		if th.TreeChanged() != moved || th.CheckedTree() != "w1" {
			t.Errorf("PR の木 %s: 木が変わった %v（want %v）、検査の木 %q", tree, th.TreeChanged(), moved, th.CheckedTree())
		}
	}
}

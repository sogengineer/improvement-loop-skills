package step_test

import (
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/progress"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/step"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

type judgeCase struct {
	name    string
	run     domain.Run
	facts   step.Facts
	entries []domain.Entry
	want    domain.GateDecision
	closes  bool
}

//declscope:shared
func judgeRun(id domain.StepID, slice string) domain.Run {
	return domain.NewRun(id, domain.NewTarget("t", slice), 1)
}

func judgeEnded(lane string, run domain.Run, d domain.GateDecision) domain.Entry {
	e, err := domain.NewJudgedEntry(domain.NewStamp(1, 1, lane, 1), run, d, false, "{}")
	if err != nil {
		panic(err)
	}
	return e
}

//declscope:shared
func judgeEntries() []domain.Entry {
	return []domain.Entry{
		domain.NewLoopStartedEntry(1, "test", "digest", 1),
		judgeEnded("r1", domain.NewRun(domain.StepIntake, domain.NewTarget("", ""), 1), domain.GatePass),
		judgeEnded("r1/t", judgeRun(domain.StepDesign, ""), domain.GatePass),
	}
}

//declscope:shared
func judgeProgress(entries []domain.Entry, human bool) progress.Progress {
	source := map[bool]string{true: "human", false: "ai"}[human]
	return progress.FoldWith(entries, func(e domain.Entry) progress.Reading {
		switch e.Run().Step() {
		case domain.StepIntake:
			return progress.NewIntakeReading([]progress.Adopted{progress.NewAdopted("t", source)})
		case domain.StepDesign:
			return progress.NewDesignReading([]progress.Slice{progress.NewSlice("a", nil, []string{"x"}), progress.NewSlice("b", nil, []string{"y"})}, []string{"c1"})
		}
		return progress.Reading{}
	})
}

func judgeCases() []judgeCase {
	intake := domain.NewRun(domain.StepIntake, domain.NewTarget("", ""), 1)
	design, impl := judgeRun(domain.StepDesign, ""), judgeRun(domain.StepImplement, "a")
	review, publish := judgeRun(domain.StepReview, ""), judgeRun(domain.StepPublish, "")
	parallel := []progress.Slice{progress.NewSlice("a", nil, []string{"x"}), progress.NewSlice("b", nil, []string{"x"})}
	ordered := []progress.Slice{progress.NewSlice("a", nil, []string{"x"}), progress.NewSlice("b", []string{"a"}, []string{"x"})}
	looped := []progress.Slice{progress.NewSlice("a", []string{"b"}, nil), progress.NewSlice("b", []string{"a"}, nil)}
	reviewBack := judgeEnded("r1/t", review, domain.GateBack)
	accept := judgeRun(domain.StepAccept, "")
	checked := []domain.Entry{domain.NewCheckRanEntry(domain.NewStamp(1, 1, "r1/t", 1), "go", "w1", true, 1, ""),
		judgeEnded("r1/t", judgeRun(domain.StepCheck, ""), domain.GatePass)}
	emptyChecked := []domain.Entry{judgeEnded("r1/t", judgeRun(domain.StepCheck, ""), domain.GatePass)}
	return []judgeCase{
		{name: "事実のステップ違い", run: intake, facts: step.NewCheckFacts(true, ""), want: domain.GateRedo},
		{name: "問いがある", run: intake, facts: step.NewIntakeFacts(nil, 0).WithQuestions(1), want: domain.GateAsk},
		{name: "採否がそろう", run: intake, facts: step.NewIntakeFacts([]step.Request{step.NewRequest("adopt", "t", ""), step.NewRequest("defer", "", "来月")}, 1), want: domain.GatePass},
		{name: "テーマの名に /", run: intake, facts: step.NewIntakeFacts([]step.Request{step.NewRequest("adopt", "a/b", "")}, 0), want: domain.GateRedo},
		{name: "見送りに条件が無い", run: intake, facts: step.NewIntakeFacts([]step.Request{step.NewRequest("defer", "", "")}, 0), want: domain.GateRedo},
		{name: "要求が0件", run: intake, facts: step.NewIntakeFacts(nil, 1), want: domain.GateRedo},
		{name: "採用枠を超える", run: intake, facts: step.NewIntakeFacts([]step.Request{step.NewRequest("adopt", "t", ""), step.NewRequest("adopt", "u", "")}, 1), want: domain.GateRedo},
		{name: "設計が通る", run: design, facts: step.NewDesignFacts(nil, 0, ordered, false), want: domain.GatePass},
		{name: "並列スライスが同じファイル", run: design, facts: step.NewDesignFacts(nil, 0, parallel, false), want: domain.GateRedo},
		{name: "先行スライスが輪", run: design, facts: step.NewDesignFacts(nil, 0, looped, false), want: domain.GateRedo},
		{name: "確かめ方の無い条件", run: design, facts: step.NewDesignFacts(nil, 1, ordered, false), want: domain.GateRedo},
		{name: "DB の形を変えるのに問いが無い", run: design, facts: step.NewDesignFacts(nil, 0, ordered, true), want: domain.GateRedo},
		{name: "目的の外れ・AI の要求", run: design, facts: step.NewDesignFacts([]string{"purpose"}, 0, ordered, false), want: domain.GateAbandon, closes: true},
		{name: "実装が宣言の内", run: impl, facts: step.NewImplementFacts(1, []string{"x"}, true, 0, false), want: domain.GatePass, closes: true},
		{name: "宣言の外を触った", run: impl, facts: step.NewImplementFacts(1, []string{"y"}, true, 0, false), want: domain.GateRedo},
		{name: "衝突", run: impl, facts: step.NewImplementFacts(1, []string{"x"}, false, 1, false), want: domain.GateRedo},
		{name: "要件の誤りの申告", run: impl, facts: step.NewImplementFacts(0, nil, false, 0, true), want: domain.GateBack},
		{name: "宣言の外を触った後の申告", run: impl, facts: step.NewImplementFacts(1, []string{"y"}, true, 0, true), want: domain.GateBack},
		{name: "2回目の申告", run: impl, facts: step.NewImplementFacts(0, nil, false, 0, true), want: domain.GateRedo,
			entries: []domain.Entry{judgeEnded("r1/t/a", impl, domain.GateBack)}},
		{name: "検査が落ちた", run: judgeRun(domain.StepCheck, ""), facts: step.NewCheckFacts(false, "w"), want: domain.GateBack},
		{name: "中の指摘", run: review, facts: step.NewReviewFacts(0, 1), want: domain.GateBack},
		{name: "2往復の後の中", run: review, facts: step.NewReviewFacts(0, 1), want: domain.GatePass, entries: []domain.Entry{reviewBack, reviewBack}},
		{name: "2往復の後の高", run: review, facts: step.NewReviewFacts(1, 0), want: domain.GateBack, entries: []domain.Entry{reviewBack, reviewBack}},
		{name: "満たさない条件がある", run: accept, facts: step.NewAcceptFacts([]string{"c1"}, 1), want: domain.GateBack},
		{name: "設計の条件を確かめていない", run: accept, facts: step.NewAcceptFacts([]string{"c2"}, 0), want: domain.GateBack},
		{name: "受け入れが通る", run: accept, facts: step.NewAcceptFacts([]string{"c1"}, 0), want: domain.GatePass},
		{name: "断られた", run: publish, facts: step.NewPublishFacts("draft", true, "", "ガードに断られた", false), want: domain.GateRedo, entries: checked},
		{name: "検査が今の木で通っていない", run: publish, facts: step.NewPublishFacts("draft", true, "w", "", false), want: domain.GateRedo, entries: checked},
		{name: "検査を一度も通っていない", run: publish, facts: step.NewPublishFacts("draft", true, "", "", false), want: domain.GateRedo},
		{name: "PR が無い", run: publish, facts: step.NewPublishFacts("", true, "w1", "", false), want: domain.GateRedo, entries: checked},
		{name: "人が draft を外した PR", run: publish, facts: step.NewPublishFacts("open", true, "w1", "", false), want: domain.GatePass, closes: true, entries: checked},
		{name: "main の取り込みで衝突", run: publish, facts: step.NewPublishFacts("draft", true, "", "", true), want: domain.GateBack, entries: checked},
		{name: "CI が落ちた", run: publish, facts: step.NewPublishFacts("draft", true, "w1", "", false).WithBack(step.WhyCI), want: domain.GateBack, entries: checked},
		{name: "CI が終わらない", run: publish, facts: step.NewPublishFacts("draft", true, "w1", "CI が終わらない", false), want: domain.GateRedo, entries: checked},
		{name: "PR が出た", run: publish, facts: step.NewPublishFacts("draft", true, "w1", "", false), want: domain.GatePass, closes: true, entries: checked},
		{name: "空の木どうし", run: publish, facts: step.NewPublishFacts("draft", true, "", "", false), want: domain.GateRedo, entries: emptyChecked},
		{name: "検査した木が分からない", run: judgeRun(domain.StepCheck, ""), facts: step.NewCheckFacts(true, ""), want: domain.GateRedo},
		{name: "数字の表が無い", run: domain.NewRun(domain.StepRetro, domain.NewTarget("", ""), 1), facts: step.NewRetroFacts(false), want: domain.GateRedo},
	}
}

func TestJudgeDecidesFromFacts(t *testing.T) {
	for _, c := range judgeCases() {
		p := judgeProgress(append(judgeEntries(), c.entries...), false)
		got := step.Judge(c.run, p, c.facts)
		if got.Decision() != c.want || got.Closes() != c.closes {
			t.Errorf("%s: %s（閉じる %v）。want %s（閉じる %v）。%s", c.name, got.Decision(), got.Closes(), c.want, c.closes, got.Why())
		}
		if got.Decision() != domain.GatePass && got.Why() == "" {
			t.Errorf("%s: 通さないのに訳が無い", c.name)
		}
	}
}

func TestJudgeAsksHumanRequestOnPurposeMiss(t *testing.T) {
	p := judgeProgress(judgeEntries(), true)
	facts := step.NewDesignFacts([]string{"purpose"}, 0, []progress.Slice{progress.NewSlice("a", nil, nil)}, false)
	if got := step.Judge(judgeRun(domain.StepDesign, ""), p, facts); got.Decision() != domain.GateAsk {
		t.Fatalf("人の要求の目的の外れで %s", got.Decision())
	}
}

func TestAnUndeclaredSliceIsToldItTouchedUndeclaredFilesNotThatItFailedToMerge(t *testing.T) {
	p := judgeProgress(judgeEntries(), false)
	got := step.Judge(judgeRun(domain.StepImplement, "a"), p, step.NewImplementFacts(1, []string{"x", "y"}, false, 0, false))
	if got.Decision() != domain.GateRedo || !strings.Contains(got.Why(), "宣言していない") {
		t.Fatalf("%s: %s", got.Decision(), got.Why())
	}
}

func TestASchemaChangePassesOnlyAfterTheHumanAnsweredTheDesignQuestion(t *testing.T) {
	design := judgeRun(domain.StepDesign, "")
	asked := judgeEnded("r1/t", design, domain.GateAsk)
	answer := domain.NewAnsweredEntry(domain.NewStamp(2, 1, "r1/t", 0), `{"choice":"approve"}`)
	slices := []progress.Slice{progress.NewSlice("a", nil, []string{"x"})}
	facts := step.NewDesignFacts(nil, 0, slices, true)
	for _, c := range []struct {
		entries []domain.Entry
		want    domain.GateDecision
	}{{nil, domain.GateRedo}, {[]domain.Entry{asked}, domain.GateRedo}, {[]domain.Entry{asked, answer}, domain.GatePass}} {
		got := step.Judge(design, judgeProgress(append(judgeEntries()[:2], c.entries...), false), facts)
		if got.Decision() != c.want {
			t.Errorf("行 %d 本の後: %s（want %s）%s", len(c.entries), got.Decision(), c.want, got.Why())
		}
	}
}

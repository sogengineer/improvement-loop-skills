//declscope:core

package engine

import (
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func FiguresTable(entries []domain.Entry, round int, budget []string) string {
	return FiguresTableIn(entries, round, budget, message.Japanese)
}

func TestFiguresCountMergedPullsThatNeededARemediation(t *testing.T) {
	pub := func(n int, state string, at domain.Instant) domain.Entry {
		return wiringEnd(t, "r1/t", domain.StepPublish, domain.GatePass, at, wiringText(t, result.Step{Publish: &result.Publish{Number: n, State: state, Tree: "T"}}))
	}
	intake := wiringText(t, result.Step{Intake: &result.Intake{Requests: []result.Request{
		{ID: "a", Verdict: "adopt", Theme: "u", Remediates: 7}, {ID: "b", Verdict: "adopt", Theme: "v", Remediates: 99},
		{ID: "c", Verdict: "adopt", Theme: "w", Remediates: 8}, {ID: "d", Verdict: "defer", Remediates: 6}}}})
	end, err := domain.NewJudgedEntry(domain.NewStamp(9, 2, "r2", 9), domain.NewRun(domain.StepIntake, domain.NewTarget("", ""), 1), domain.GatePass, false, intake)
	if err != nil {
		t.Fatal(err)
	}
	entries := []domain.Entry{domain.NewLoopStartedEntry(0, "go-2", "d", 2), pub(7, "draft", 1), pub(8, "draft", 2), pub(6, "draft", 3),
		pub(7, "merged", 4), pub(6, "merged", 5), pub(5, "merged", 6), end}
	table := FiguresTable(entries, 2, nil)
	if !strings.Contains(table, "| N5 | 変更失敗率: マージした PR のうち、後で直しが要った割合（ループ全体） | 33%（3 件中 1 件） |") {
		t.Fatalf("N5 が数えられていない:\n%s", table)
	}
}

func TestFiguresNameTheBreakdownOfTheMedianAsTheRoundTotal(t *testing.T) {
	table := FiguresTable([]domain.Entry{domain.NewLoopStartedEntry(0, "go-2", "d", 1)}, 1, nil)
	if !strings.Contains(table, "| N2 | PR までの時間（テーマごとの中央値）と、周の合計の内訳（並んで走るので、和は中央値と比べない） | 中央値 0 分（周の合計: 実行 0 分・") {
		t.Fatalf("N2 の内訳が周の合計と読めない:\n%s", table)
	}
}

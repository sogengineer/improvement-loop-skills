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

func TestFiguresSplitTheGapsIntoRunsWhoseUsageIsUnknown(t *testing.T) {
	missing := func(at domain.Instant, id domain.StepID, why string) domain.Entry {
		return wiringEnd(t, "r1/t", id, domain.GatePass, at, "{}").WithUsage(domain.NewMissingUsage(why))
	}
	known := []domain.Entry{missing(1, domain.StepCheck, "engine_step"), missing(2, domain.StepDesign, domain.NotStartedUsage)}
	unknown := []domain.Entry{missing(3, domain.StepReview, "not_reported"), missing(4, domain.StepReview, "not_reported"), missing(5, domain.StepAccept, "")}
	for _, c := range []struct {
		entries []domain.Entry
		ja, en  string
	}{
		{known, "トークンの欠け 2 行・寄せた読めない行 0 行", "log entries missing tokens 2, unreadable log entries set aside 0"},
		{append(known, unknown...), "トークンの欠け 5 行（うち量の分からない実行 3 行: accept 1・review 2）・寄せた読めない行 0 行",
			"log entries missing tokens 5 (of which runs with unknown usage 3: accept 1, review 2), unreadable log entries set aside 0"},
	} {
		if ja, en := tableCell(FiguresTable(c.entries, 1, nil), "N8"), tableCell(FiguresTableIn(c.entries, 1, nil, message.English), "N8"); ja != c.ja || en != c.en {
			t.Errorf("N8\n日本語 %q\n英語 %q", ja, en)
		}
	}
}

func TestFiguresCountTheChecksThatPassedAfterFailingOnTheSameTree(t *testing.T) {
	ran := func(at domain.Instant, passed bool) domain.Entry {
		return domain.NewCheckRanEntry(domain.NewStamp(at, 1, "r1/t", int64(at)), "go", "T", passed, domain.Minute, "")
	}
	entries := []domain.Entry{ran(1, false), ran(2, true)}
	if got := tableCell(FiguresTable(entries, 1, nil), "N3"); got != "2 分（うち全部を回した検査 0 分）・同じ木で落ちた後に通った検査 1 件" {
		t.Errorf("日本語の N3 %q", got)
	}
	if got := tableCell(FiguresTableIn(entries, 1, nil, message.English), "N3"); got != "2 min (of which full checks 0 min), checks that passed after failing on the same tree 1" {
		t.Errorf("英語の N3 %q", got)
	}
}

func TestFiguresNameTheBreakdownOfTheMedianAsTheRoundTotal(t *testing.T) {
	table := FiguresTable([]domain.Entry{domain.NewLoopStartedEntry(0, "go-2", "d", 1)}, 1, nil)
	if !strings.Contains(table, "| N2 | PR までの時間（テーマごとの中央値）と、周の合計の内訳（並んで走るので、和は中央値と比べない） | 中央値 0 分（周の合計: 実行 0 分・") {
		t.Fatalf("N2 の内訳が周の合計と読めない:\n%s", table)
	}
}

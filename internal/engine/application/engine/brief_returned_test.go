//declscope:core

package engine

import (
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

// WHY: main の取り込みのレーンはスライスの形の対象を持つので、PR の公開から戻された直しがスライスの実装の文になると、戻された理由が渡らない
func TestAFixReturnedFromPublishReadsTheSameOnTheThemeAndTheMainLane(t *testing.T) {
	for _, c := range []struct{ refused, want string }{
		{wrap.CIRefusal + "check", "CI の落ちの直し"},
		{wrap.PrePublishRefusal + "落ちた", "PR の前の検査の後の直し"},
		{wrap.ConflictRefusal + "a.go", conflictTask},
	} {
		for _, slice := range []string{"", "main-1"} {
			lane := movedThemeLane
			if slice != "" {
				lane += "/" + slice
			}
			raw, err := encodeResult(&result.Step{Publish: &result.Publish{Refused: c.refused}})
			if err != nil {
				t.Fatal(err)
			}
			back, err := domain.NewJudgedEntry(domain.NewStamp(1, 1, lane, 1), domain.NewRun(domain.StepPublish, domain.NewTarget("t", slice), 1), domain.GateBack, false, raw)
			if err != nil {
				t.Fatal(err)
			}
			got := task(wrap.BriefInputs{Order: shape.Order{Round: 1, Lane: lane, Theme: "t", Slice: slice, Step: domain.StepImplement}, Entries: []domain.Entry{back}})
			if !strings.HasPrefix(got, c.want) || !strings.Contains(got, c.refused) || strings.Contains(got, "スライス main-") {
				t.Errorf("レーン %s・%q で戻された直しの仕事: %q", lane, c.refused, got)
			}
		}
	}
}

func TestAFixAfterAFailedCheckIsToldWhereTheWholeOutputOfThatRunIs(t *testing.T) {
	const head = "\n検査の出力（上の抜粋に原因が無いときに読む。大きい出力は末尾だけで、先頭を切ったことが頭の1行にある。"
	ended := func(at domain.Instant, id domain.StepID, d domain.GateDecision, s result.Step) domain.Entry {
		return wiringEnd(t, movedThemeLane, id, d, at, wiringText(t, s))
	}
	fix := func(entries ...domain.Entry) string {
		return task(wrap.BriefInputs{Order: shape.Order{Round: 1, Lane: movedThemeLane, Token: 9, Theme: "t", Step: domain.StepImplement, ResultPath: "/loop/steps/now.result.json"}, Entries: entries})
	}
	passed := ended(1, domain.StepCheck, domain.GatePass, result.Step{Check: &result.Check{Tree: "T", Passed: true}})
	checked := ended(4, domain.StepCheck, domain.GateBack, result.Step{Check: &result.Check{Tree: "T", Failures: "抜粋"}})
	refused := func(why string) domain.Entry {
		return ended(6, domain.StepPublish, domain.GateBack, result.Step{Publish: &result.Publish{Refused: why}})
	}
	for _, c := range []struct {
		name, got string
		token     int64
	}{
		{"検査", fix(passed, checked), 4},
		{"PR の前の検査", fix(checked, passed, refused(wrap.PrePublishRefusal+"抜粋")), 6},
	} {
		if _, place, _ := strings.Cut(c.got, head); !strings.HasSuffix(place, "）: "+wrap.StepFile("/loop/steps", movedThemeLane, c.token, ".check.log")) || !strings.Contains(c.got, "抜粋"+head) {
			t.Errorf("%s の後の直しに、落ちた実行の出力の場所が無い: %q", c.name, c.got)
		}
	}
	for _, why := range []string{wrap.CIRefusal + "check", wrap.ConflictRefusal + "a.go"} {
		if got := fix(refused(why)); strings.Contains(got, head) {
			t.Errorf("出力を残さない %q の直しに場所を書いた: %q", why, got)
		}
	}
}

func TestTheNextDesignReadsWhyTheImplementationSentTheThemeBackSinceTheLastDesign(t *testing.T) {
	const head = "\n- 実装からの申告"
	reported := func(at domain.Instant, lane, why string) domain.Entry {
		return wiringEnd(t, lane, domain.StepImplement, domain.GateBack, at, wiringText(t, result.Step{Implement: &result.Implement{Defect: why}}))
	}
	designed := func(at domain.Instant, d domain.GateDecision) domain.Entry {
		return wiringEnd(t, movedThemeLane, domain.StepDesign, d, at, wiringText(t, result.Step{Design: &result.Design{Document: "/d.md"}}))
	}
	entries := []domain.Entry{
		designed(1, domain.GatePass),
		reported(2, "r1/t/a", "b.go も\n直す"),
		reported(3, "r1/t2/a", "よそのテーマ"),
		designed(4, domain.GateAsk),
		designed(5, domain.GatePass),
		reported(6, movedThemeLane, "c.go も直す"),
	}
	for _, c := range []struct {
		upto int
		want []string
	}{{1, nil}, {3, []string{"r1/t/a）: b.go も 直す"}}, {4, []string{"r1/t/a）: b.go も 直す"}}, {5, nil}, {6, []string{movedThemeLane + "）: c.go も直す"}}} {
		got := strings.Split(Briefs{}.documents(domain.StepDesign, wrap.BriefInputs{Order: shape.Order{Round: 1, Theme: "t", Lane: movedThemeLane}, Entries: entries[:c.upto]}), head)[1:]
		if len(got) != len(c.want) {
			t.Fatalf("%d 行目までの申告: %q（期待 %q）", c.upto, got, c.want)
		}
		for i, want := range c.want {
			if !strings.HasSuffix(got[i], want) {
				t.Errorf("%d 行目までの申告: %q（期待 %q）", c.upto, got[i], want)
			}
		}
	}
}

func TestAReportIsHandedOverOnceAndOnlyWhileItsLaneHasNotPassed(t *testing.T) {
	ended := func(at domain.Instant, lane string, d domain.GateDecision, why string) domain.Entry {
		return wiringEnd(t, lane, domain.StepImplement, d, at, wiringText(t, result.Step{Implement: &result.Implement{Defect: why}}))
	}
	design := wiringEnd(t, movedThemeLane, domain.StepDesign, domain.GatePass, 1, wiringText(t, result.Step{Design: &result.Design{Document: "/d.md"}}))
	entries := []domain.Entry{
		design,
		ended(2, "r1/t/a", domain.GateAsk, "問いと一緒の申告"),
		ended(3, "r1/t/a", domain.GatePass, ""),
		ended(4, "r1/t/c", domain.GateRedo, "c の古い申告"),
		ended(5, "r1/t/c", domain.GateRedo, "c の新しい申告"),
		ended(6, "r1/t/b", domain.GateBack, "b の申告"),
		ended(7, "r1/t/b", domain.GateRedo, ""),
	}
	_, got, _ := strings.Cut(defectReports(entries, movedThemeLane), "レーン ")
	if strings.Contains(got, "問いと一緒") || strings.Contains(got, "古い") || strings.Count(got, "\n- ") != 1 ||
		!strings.HasPrefix(got, "r1/t/b）: b の申告\n") || !strings.HasSuffix(got, "r1/t/c）: c の新しい申告") {
		t.Errorf("設計に渡す申告: %q", got)
	}
}

const returnedPastHead = "（新しい順。もう直した物も含む）:\n"

func returnedReview(t *testing.T, at domain.Instant, lane string, d domain.GateDecision, found ...result.Finding) domain.Entry {
	t.Helper()
	raw, err := encodeResult(&result.Step{Review: &result.Review{Findings: found}})
	if err != nil {
		t.Fatal(err)
	}
	e, err := domain.NewJudgedEntry(domain.NewStamp(at, 1, lane, int64(at)), domain.NewRun(domain.StepReview, domain.NewTarget("t", ""), 1), d, false, raw)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func returnedFix(entries []domain.Entry) string {
	return task(wrap.BriefInputs{Order: shape.Order{Round: 1, Lane: movedThemeLane, Theme: "t", Step: domain.StepImplement}, Entries: entries})
}

func TestTheReviewFixReadsTheEarlierFindingsOfTheSameThemeAfterTheLastOnes(t *testing.T) {
	found := func(severity, at, text string) result.Finding {
		return result.Finding{ID: "f1", Severity: severity, Location: at, Text: text, Evidence: text + "の証拠"}
	}
	entries := []domain.Entry{
		returnedReview(t, 1, movedThemeLane, domain.GateBack, found("high", "a.go:1", "最初の穴"), found("low", "a.go:2", "書き方")),
		returnedReview(t, 2, movedThemeLane, domain.GatePass, found("low", "a.go:3", "軽い物")),
		returnedReview(t, 3, movedThemeLane, domain.GateBack, found("medium", "b.go:1", "次の穴")),
		returnedReview(t, 4, "r1/u", domain.GateBack, found("high", "c.go:1", "よその穴")),
		returnedReview(t, 5, movedThemeLane, domain.GateBack, found("high", "b.go:2", "今回の穴")),
	}
	first := returnedFix(entries[:1])
	if !strings.HasPrefix(first, reviewFixTask) || !strings.Contains(first, "最初の穴の証拠") || strings.Contains(first, "回前") || strings.Contains(first, "塞がない") {
		t.Errorf("1回目の直しの仕事: %q", first)
	}
	now, past, _ := strings.Cut(returnedFix(entries), returnedPastHead)
	if !strings.HasPrefix(now, reviewFixTask) || past != "- 1回前 b.go:1: 次の穴\n- 3回前 a.go:1: 最初の穴" {
		t.Errorf("今回の分 %q\n前の回までの分 %q", now, past)
	}
	for _, want := range []string{
		"今回の穴の証拠",
		"\n今回の指摘が、下にある前の回までの指摘と同じ条件か同じ作りへの物なら（形が違っていても）、今回の穴だけを塞がない。穴が出続ける元の作りを、もっと単純な物に替えて、まとめて直す",
		"（この直しでは、設計と違う作りにしてよい。受け入れの条件・人が決めたこと・DB の形は変えず、依存も足さない）。",
		"それでは直せないときは、questions で人に問う（kind は repair）。",
		"replies に書くのは、上にある今回の指摘だけ。\n前の回までのレビューの中以上の指摘",
	} {
		if !strings.Contains(now, want) {
			t.Errorf("同じ作りへの指摘が続いたときの求めに %q が無い: %q", want, now)
		}
	}
}

func TestTheEarlierFindingsAreCutFromTheOldestSoThatTheFixBriefStaysReadable(t *testing.T) {
	var entries []domain.Entry
	for at := domain.Instant(1); at <= 60; at++ {
		entries = append(entries, returnedReview(t, at, movedThemeLane, domain.GateBack, result.Finding{ID: "f1", Severity: "high", Location: "a.go", Text: strings.Repeat("穴", 400)}))
	}
	_, past, _ := strings.Cut(returnedFix(entries), returnedPastHead)
	if n := len([]rune(past)); n < 9_000 || n > 10_000 || !strings.HasPrefix(past, "- 1回前 ") || strings.Contains(past, "- 59回前 ") {
		t.Errorf("前の回までの分が %d 字: %.40q", n, past)
	}
}

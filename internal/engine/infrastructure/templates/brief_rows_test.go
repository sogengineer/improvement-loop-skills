//declscope:namespace templates

package templates

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/engine"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func rowsBrief(t *testing.T, b engine.Briefs, id domain.StepID, o shape.Order, entries []domain.Entry, conflicts ...string) string {
	t.Helper()
	o.Step = id
	text, err := b.Render(id, wrap.BriefInputs{Order: o, Entries: entries, Conflicts: conflicts})
	if err != nil {
		t.Fatal(err)
	}
	return text
}

func rowsOrder(lane, theme, slice string) shape.Order {
	return shape.Order{Loop: "/loop", Round: 1, Lane: lane, Theme: theme, Slice: slice, Attempt: 1}
}

func rowsWant(t *testing.T, text string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("依頼文に %q が無い:\n%s", want, text)
		}
	}
}

func rowsText(t *testing.T, r result.Step) string {
	t.Helper()
	raw, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func rowsEnd(t *testing.T, lane, theme string, id domain.StepID, d domain.GateDecision, at domain.Instant, text string) domain.Entry {
	t.Helper()
	e, err := domain.NewJudgedEntry(domain.NewStamp(at, 1, lane, int64(at)), domain.NewRun(id, domain.NewTarget(theme, ""), 1), d, false, text)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func rowsAsked(t *testing.T, lane string, id domain.StepID, at domain.Instant, question, choice, text string) []domain.Entry {
	t.Helper()
	asked := rowsText(t, result.Step{Questions: []result.Question{{ID: "q", Title: question, Choices: []result.Choice{{ID: "c", Label: choice, Effect: choice + "の効き"}}}}})
	answer, err := json.Marshal(result.Answer{Question: "q", Choice: "c", Text: text})
	if err != nil {
		t.Fatal(err)
	}
	return []domain.Entry{rowsEnd(t, lane, "t", id, domain.GateAsk, at, asked), domain.NewAnsweredEntry(domain.NewStamp(at+1, 1, lane, 0), string(answer))}
}

func TestAnswersOfTheThemeReachTheLaterStepsOfTheSameThemeOnly(t *testing.T) {
	b := engine.NewBriefs(New(), "")
	entries := rowsAsked(t, "r1/t/s1", domain.StepImplement, 1, "スライスの問い", "そのまま", "補足の字")
	entries = append(entries, rowsAsked(t, "r1/t", domain.StepDesign, 3, "設計の問い", "承認する", "")...)
	entries = append(entries, rowsAsked(t, "r1/u", domain.StepDesign, 5, "よその問い", "よその答え", "")...)
	entries = append(entries, rowsEnd(t, "r1/t/s1", "t", domain.StepImplement, domain.GatePass, 7, "{}"))
	for _, id := range []domain.StepID{domain.StepImplement, domain.StepReview, domain.StepAccept} {
		text := rowsBrief(t, b, id, rowsOrder("r1/t", "t", ""), entries)
		rowsWant(t, text, "このテーマで決まったこと", "スライスの問い", "そのまま", "そのままの効き", "補足の字", "設計の問い", "承認する")
		if strings.Contains(text, "よそ") {
			t.Errorf("%s にほかのテーマの答えが入った:\n%s", id, text)
		}
	}
	if text := rowsBrief(t, b, domain.StepDesign, rowsOrder("r1/t", "t", ""), entries); strings.Contains(text, "## このテーマで決まったこと") {
		t.Errorf("設計の依頼文に決まったことが入った:\n%s", text)
	}
}

func TestEachThemeOfTheRoundGetsItsOwnDecisionSymbolOnlyWithADecisionsFile(t *testing.T) {
	intake := rowsText(t, result.Step{Intake: &result.Intake{Requests: []result.Request{
		{ID: "a", Title: "a", Source: "human", Verdict: "adopt", Theme: "t"},
		{ID: "b", Title: "b", Source: "human", Verdict: "adopt", Theme: "u"},
		{ID: "c", Title: "c", Source: "human", Verdict: "adopt", Theme: "v"}}}})
	entries := []domain.Entry{domain.NewLoopStartedEntry(1, "go-2", "d", 1), rowsEnd(t, "r1", "", domain.StepIntake, domain.GatePass, 1, intake)}
	with := engine.NewBriefs(New(), "").WithProject(engine.Project{Decisions: "docs/decisions.md"})
	without := engine.NewBriefs(New(), "")
	for i, theme := range []string{"t", "u", "v"} {
		for _, id := range []domain.StepID{domain.StepDesign, domain.StepImplement} {
			o := rowsOrder("r1/"+theme, theme, "")
			rowsWant(t, rowsBrief(t, with, id, o, entries), fmt.Sprintf("この周の 3 テーマのうち %d 番目", i+1), fmt.Sprintf("最後の記号から %d 番目の空き", i+1), "3 ずつ飛ばす")
			if text := rowsBrief(t, without, id, o, entries); strings.Contains(text, "テーマのうち") {
				t.Errorf("決定の記録の設定が無いのに記号の行がある:\n%s", text)
			}
		}
	}
}

func TestTheConflictTaskAsksToRenumberDecisionSymbols(t *testing.T) {
	const want = "引いている所も全部直す"
	b := engine.NewBriefs(New(), "").WithProject(engine.Project{Decisions: "docs/decisions.md"})
	o := rowsOrder("r1/t", "t", "")
	refused := rowsText(t, result.Step{Publish: &result.Publish{Refused: "衝突した"}})
	rowsWant(t, rowsBrief(t, b, domain.StepImplement, o, []domain.Entry{rowsEnd(t, "r1/t", "t", domain.StepPublish, domain.GateBack, 1, refused)}), want)
	rowsWant(t, rowsBrief(t, b, domain.StepImplement, rowsOrder("r1/t/main-1", "t", "main-1"), nil, "docs/decisions.md"), want)
	if text := rowsBrief(t, b, domain.StepImplement, o, nil); strings.Contains(text, want) {
		t.Errorf("衝突の無い実装に振り直しの文がある:\n%s", text)
	}
}

func TestTheDesignBriefNamesTheDocumentPathOfTheThemeLane(t *testing.T) {
	o := rowsOrder("r1/t", "t", "")
	want := engine.DesignDocument(o)
	if want != "/loop/r1-"+wrap.LaneName("r1/t")+"-design.md" {
		t.Fatalf("場所 %q", want)
	}
	rowsWant(t, rowsBrief(t, engine.NewBriefs(New(), ""), domain.StepDesign, o, nil), "設計書を書く場所: "+want+"\n")
}

func TestAQuestionBeforeTheStepStartsDoesNotHideThePreviousTry(t *testing.T) {
	b := engine.NewBriefs(New(), "")
	refused := rowsEnd(t, "r1/t", "t", domain.StepDesign, domain.GateRedo, 1, "{}").WithNote("確かめ方が無い")
	held := rowsAsked(t, "r1/t", domain.StepDesign, 2, "空きの問い", "もう一度", "")
	held[0] = held[0].WithUsage(domain.NewMissingUsage(domain.NotStartedUsage))
	rowsWant(t, rowsBrief(t, b, domain.StepDesign, rowsOrder("r1/t", "t", ""), append([]domain.Entry{refused}, held...)), "確かめ方が無い")
	if text := rowsBrief(t, b, domain.StepDesign, rowsOrder("r1/t", "t", ""), held); strings.Contains(text, "前の試行の通過判定") {
		t.Errorf("始めていない回を、前の試行として渡した:\n%s", text)
	}
}

func TestTheAnswerToAQuestionBeforeTheStepStartsIsNotHandedOnAsADecision(t *testing.T) {
	b := engine.NewBriefs(New(), "")
	for _, id := range []domain.StepID{domain.StepDesign, domain.StepImplement} {
		for _, at := range []struct{ decided, held domain.Instant }{{1, 3}, {3, 1}} {
			decided := rowsAsked(t, "r1/t", domain.StepDesign, at.decided, "列を足すか", "足す", "仕様の補足")
			held := rowsAsked(t, "r1/t", domain.StepDesign, at.held, "空きの問い", "もう一度", "空きの補足")
			held[0] = held[0].WithUsage(domain.NewMissingUsage(domain.NotStartedUsage))
			entries := append(slices.Clone(decided), held...)
			if at.held < at.decided {
				entries = append(slices.Clone(held), decided...)
			}
			text := rowsBrief(t, b, id, rowsOrder("r1/t", "t", ""), entries)
			rowsWant(t, text, "仕様の補足")
			if strings.Contains(text, "空きの") {
				t.Errorf("%s の依頼文に、空きの問いへの答えが決定として入った:\n%s", id, text)
			}
		}
	}
}

func TestEveryFieldOfFindingsAndUnmetCriteriaReachesTheFixBrief(t *testing.T) {
	b := engine.NewBriefs(New(), "")
	review := rowsText(t, result.Step{Review: &result.Review{Findings: []result.Finding{{ID: "f-id", Severity: "medium", Location: "f-location", Evidence: "f-evidence", Text: "f-text"}}}})
	accept := rowsText(t, result.Step{Accept: &result.Accept{Criteria: []result.CriterionVerdict{
		{ID: "c-unmet", Verdict: "unmet", Evidence: "c-unmet-reason"}, {ID: "c-blind", Verdict: "unverifiable", Evidence: "c-blind-reason"}}}})
	for _, c := range []struct {
		from  domain.StepID
		text  string
		wants []string
	}{
		{domain.StepReview, review, []string{"f-id", "medium", "f-location", "f-evidence", "f-text"}},
		{domain.StepAccept, accept, []string{"c-unmet: unmet", "c-unmet-reason", "c-blind: unverifiable", "c-blind-reason"}},
	} {
		entries := []domain.Entry{rowsEnd(t, "r1/t", "t", c.from, domain.GateBack, 1, c.text)}
		rowsWant(t, rowsBrief(t, b, domain.StepImplement, rowsOrder("r1/t", "t", ""), entries), c.wants...)
	}
}

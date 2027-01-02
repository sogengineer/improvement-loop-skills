//declscope:namespace templates

package templates

import (
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/engine"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func TestTheNextTryReadsTheRefusedReplyAndWhyItWasRefused(t *testing.T) {
	b := engine.NewBriefs(New(), "")
	o := rowsOrder("r1/t", "t", "")
	o.Step = domain.StepReview
	refusal := []string{"severity が違う", "id が重複"}
	for _, c := range []struct {
		refused shape.Outcome
		want    string
	}{
		{shape.Outcome{Refusal: refusal, Reply: "前に見つけた穴 {{task}}\n"}, "前に見つけた穴 {{task}}\n"},
		{shape.Outcome{Refusal: refusal, Reply: strings.Repeat("穴", 30_000)}, "\n" + strings.Repeat("穴", 30_000) + "\n"},
		{shape.Outcome{Refusal: refusal, Reply: strings.Repeat("穴", 30_001)}, "\n" + strings.Repeat("穴", 30_000) + "\n"},
		{shape.Outcome{Refusal: refusal}, ""},
		{shape.Outcome{}, ""},
	} {
		text, err := b.Render(domain.StepReview, wrap.BriefInputs{Order: o, Refused: c.refused})
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(text, "## 前の返答（形だけ直す）"); got != (c.want != "") {
			t.Errorf("前の返答の節 %v（返答は %d 字）", got, len([]rune(c.refused.Reply)))
		}
		if c.want != "" && (!strings.Contains(text, "- severity が違う\n- id が重複") || !strings.Contains(text, c.want)) {
			t.Errorf("断られた理由か、前の返答の頭が無い（返答は %d 字）", len([]rune(c.refused.Reply)))
		}
	}
}

func TestTheWordsOfARetryReachEveryLaterStepOfTheSameThemeOnly(t *testing.T) {
	b := engine.NewBriefs(New(), "")
	retry := func(at domain.Instant, lane, text string) domain.Entry {
		return domain.NewInstructionEntry(domain.NewStamp(at, 1, lane, 0), domain.Retry).WithNote(text)
	}
	entries := []domain.Entry{
		retry(1, "r1/t", "古い控えを消す処理は外す"), retry(2, "r1/t/s1", "画面は変えない"), retry(3, "r1/t", ""),
		retry(4, "r1/u", "よそのテーマの指示"), retry(5, "r1", "周の指示"), retry(6, "r1/tt", "名が似たテーマの指示"),
		retry(7, "r1/t", " \n"), domain.NewInstructionEntry(domain.NewStamp(8, 1, "r1/t/s2", 0), domain.Abandon).WithNote("やめる訳"),
	}
	for _, id := range []domain.StepID{domain.StepDesign, domain.StepImplement, domain.StepReview, domain.StepAccept} {
		text := rowsBrief(t, b, id, rowsOrder("r1/t", "t", ""), entries)
		rowsWant(t, text, "## このテーマで決まったこと", "人の指示: 古い控えを消す処理は外す\n", "人の指示: 画面は変えない\n")
		if strings.Contains(text, "よその") || strings.Contains(text, "周の指示") || strings.Contains(text, "名が似た") || strings.Count(text, "のときの人の指示") != 2 {
			t.Errorf("%s に、ほかのレーンか空の指示が入った:\n%s", id, text)
		}
	}
	for _, id := range []domain.StepID{domain.StepIntake, domain.StepRetro} {
		text := rowsBrief(t, b, id, rowsOrder("r1", "", ""), entries)
		rowsWant(t, text, "人の指示: 周の指示\n")
		if strings.Contains(text, "よその") || strings.Contains(text, "古い控え") {
			t.Errorf("%s にテーマの指示が入った:\n%s", id, text)
		}
	}
}

func TestOnlyTheReviewBriefTellsTheLeaseEndAndForbidsStartingAnotherCLI(t *testing.T) {
	b := engine.NewBriefs(New(), "")
	o := rowsOrder("r1/t", "t", "")
	o.LeaseUntil = domain.Instant(0).Add(25*60*domain.Minute + 7*domain.Minute + domain.Minute/2)
	rowsWant(t, rowsBrief(t, b, domain.StepReview, o, nil), "- リースの終わり: 01:07（UTC）", "別の AI の CLI（codex・claude・gemini など）を起こさない", "date -u +%H:%M")
	for _, id := range []domain.StepID{domain.StepIntake, domain.StepDesign, domain.StepImplement, domain.StepAccept, domain.StepRetro} {
		if text := rowsBrief(t, b, id, o, nil); strings.Contains(text, "リースの終わり") {
			t.Errorf("%s の依頼文に時刻がある:\n%s", id, text)
		}
	}
	o.LeaseUntil = 0
	if text := rowsBrief(t, b, domain.StepReview, o, nil); strings.Contains(text, "- リースの終わり:") {
		t.Errorf("リースの無い独立レビューに時刻がある:\n%s", text)
	}
}

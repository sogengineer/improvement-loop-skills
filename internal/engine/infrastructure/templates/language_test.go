//declscope:namespace templates

package templates

import (
	"regexp"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/brief"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/reply"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/step"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func languageBrief(t *testing.T, id domain.StepID, l message.Language) string {
	t.Helper()
	in := agentInputs(id)
	in.Language = l
	text, err := brief.Render(id, in)
	if err != nil {
		t.Fatal(err)
	}
	return text
}

func TestAnEnglishBriefDiffersOnlyInTheLanguageLines(t *testing.T) {
	for _, row := range step.Table() {
		if row.Template() == "" {
			continue
		}
		id := row.ID()
		ja, unset := languageBrief(t, id, message.Japanese), languageBrief(t, id, "")
		if ja != unset {
			t.Errorf("%s: 欄の無い設定が ja と違う", id)
		}
		jaSketch, _ := reply.Sketch(id)
		enSketch, _ := reply.SketchIn(id, message.English)
		want := strings.Replace(ja, jaSketch, enSketch, 1)
		for _, pair := range [][2]string{{"。日本語で書く。", "。英語で書く。"}, {"コミットメッセージは日本語で", "コミットメッセージは英語で"}, {"label が「作りを見直す」", "label が「Rework the design」"}} {
			want = strings.Replace(want, pair[0], pair[1], 1)
		}
		if got := languageBrief(t, id, message.English); got != want {
			t.Errorf("%s の英語の依頼文が、挙げた行の外でも違う:\n%s", id, got)
		}
	}
}

func TestTheJapaneseBriefKeepsItsLanguageLines(t *testing.T) {
	text := languageBrief(t, domain.StepImplement, message.Japanese)
	for _, want := range []string{"結果を下の「返答の形」で返す。日本語で書く。\n", "- コミットメッセージは日本語で書き、", "label が「作りを見直す」の選択肢を入れる。"} {
		if !strings.Contains(text, want) {
			t.Errorf("%q が無い", want)
		}
	}
}

func TestTheChoiceAskedByTheEnglishBriefPassesTheCheck(t *testing.T) {
	asked := regexp.MustCompile(`label が「([^」]+)」`).FindStringSubmatch(languageBrief(t, domain.StepDesign, message.English))
	if asked == nil {
		t.Fatal("依頼文に直しの選択肢が無い")
	}
	question := "```loop-result\n" + `{"questions":[{"id":"q1","kind":"repair","title":"How to fix the gap?","premise":"A reply can be lost.","choices":[{"id":"rework","label":"` +
		asked[1] + `","effect":"The design changes."},{"id":"patch","label":"Patch it","effect":"One case is fixed."}],"recommended":"rework","why":"It keeps coming back."}]}` + "\n```"
	if _, problems := reply.CheckEnglish(domain.StepDesign, question); len(problems) > 0 {
		t.Errorf("依頼文の字を入れた問いを断った: %v", problems)
	}
}

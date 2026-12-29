package reply

import (
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func languageQuestion(kind, title, label string) string {
	return fenced(`{"questions":[{"id":"q1","kind":"` + kind + `","title":"` + title + `","premise":"The search is slow today.","choices":[` +
		`{"id":"keep","label":"` + label + `","effect":"Nothing changes."},{"id":"drop","label":"Remove it","effect":"Users lose it."}],` +
		`"recommended":"keep","why":"It is the smaller change."}]}`)
}

func TestAPlainEnglishQuestionReachesThePerson(t *testing.T) {
	for _, title := range []string{
		"Keep the Read-only mode?", "Label AI-generated text?", "Is true/false enough?", "Run it 24/7?", "Ship v2 now?",
		"Wait for the 2nd reply?", "Allow 10GB per user?", "Keep the old search and/or the new one?",
		"Move the site to Next.js?", "Is Vue.js the right choice?", "Draw it with D3.js or Chart.js?",
	} {
		if _, problems := CheckEnglish(domain.StepDesign, languageQuestion("decision", title, "Keep it")); len(problems) > 0 {
			t.Errorf("%q を断った: %v", title, problems)
		}
	}
}

func TestAnEnglishQuestionWithCodeNamesIsRefused(t *testing.T) {
	for name, title := range map[string]string{
		"頭が斜線のパス":  "Remove /tmp now?",
		"斜線2つのパス":  "Remove src/app/main now?",
		"かっこの中のパス": "Keep the file (/etc) now?",
		"ファイルの名前":  "Remove main.go now?",
		"ハッシュ":     "Revert 1f0c3de now?",
		"番号":       "Fix #12 now?",
		"コードの囲み":   "Keep `a` now?",
		"全角のハッシュ":  "Revert １ｆ０ｃ３ｄｅ now?",
		"大文字のハッシュ": "Revert 1F0C3DE now?",
		"js のファイル": "Remove config.js now?",
	} {
		if _, problems := CheckEnglish(domain.StepDesign, languageQuestion("decision", title, "Keep it")); len(problems) == 0 {
			t.Errorf("%s: %q を受けた", name, title)
		}
	}
}

func TestAnEnglishRepairQuestionNeedsTheEnglishRethinkChoice(t *testing.T) {
	if _, problems := CheckEnglish(domain.StepDesign, languageQuestion("repair", "How to fix the gap?", QuestionRethinkChoice(message.English))); len(problems) > 0 {
		t.Errorf("英語の選択肢を断った: %v", problems)
	}
	for _, label := range []string{"作りを見直す", "Keep it"} {
		_, problems := CheckEnglish(domain.StepDesign, languageQuestion("repair", "How to fix the gap?", label))
		if !strings.Contains(strings.Join(problems, "\n"), "Rework the design") {
			t.Errorf("%q だけの直しの問いを受けた: %v", label, problems)
		}
	}
}

func TestCheckAtPicksTheQuestionRulesOfTheLanguage(t *testing.T) {
	reply := languageQuestion("decision", "Ship v2 now?", "Keep it")
	for language, taken := range map[message.Language]bool{message.English: true, message.Japanese: false, "": false} {
		if _, problems := CheckAt("/d", "/b", language)(domain.StepDesign, reply); (len(problems) == 0) != taken {
			t.Errorf("%q: %v", language, problems)
		}
	}
}

func TestTheEnglishSketchDoublesOnlyTheQuestionLengths(t *testing.T) {
	for _, id := range domain.StepIDs() {
		ja, _ := Sketch(id)
		en, ok := SketchIn(id, message.English)
		head, jaQuestions, _ := strings.Cut(ja, `"questions"?`)
		enHead, enQuestions, _ := strings.Cut(en, `"questions"?`)
		if !ok || head != enHead {
			t.Errorf("%s: 問いの外が替わった:\n%s", id, en)
		}
		want := jaQuestions
		for _, pair := range [][2]string{{`"title": 文字列（80字`, `"title": 文字列（160字`}, {`"premise": 文字列（200字`, `"premise": 文字列（400字`},
			{`"label": 文字列（40字`, `"label": 文字列（80字`}, {`"effect": 文字列（100字`, `"effect": 文字列（200字`}, {`"why": 文字列（120字`, `"why": 文字列（240字`}} {
			want = strings.Replace(want, pair[0], pair[1], 1)
		}
		if enQuestions != want {
			t.Errorf("%s の問いの字数:\n%s", id, enQuestions)
		}
		for _, l := range []message.Language{message.Japanese, ""} {
			if got, _ := SketchIn(id, l); got != ja {
				t.Errorf("%s: %q の見本が日本語と違う", id, l)
			}
		}
	}
}

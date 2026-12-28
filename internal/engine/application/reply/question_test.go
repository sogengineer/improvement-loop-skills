package reply

import (
	"strings"
	"testing"
	"unicode"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func questionWith(kind, title, label string) string {
	return `{"questions":[{"id":"q1","kind":"` + kind + `","title":"` + title + `","premise":"前提","choices":[` +
		`{"id":"keep","label":"` + label + `","effect":"変わらない"},{"id":"drop","label":"消す","effect":"直す"}],"recommended":"keep","why":"小さい"}]}`
}

func TestQuestionRefusesSymbolsPathsAndHashes(t *testing.T) {
	cases := map[string]string{
		"記号":        "S4 を残すか",
		"番号":        "#12 を直すか",
		"スネーク":      "retry_count を変えるか",
		"パス":        "src/app/main を消すか",
		"ファイルの名前":   "main.go を消すか",
		"ハッシュ":      "1f0c3de の変更を戻すか",
		"全角の英数":     "Ｓ４を残すか",
		"コードの囲み":    "`a` を残すか",
		"絶対パス":      "/Users/me を消すか",
		"ひらがな以外の記号": "AC3 を満たすか",
	}
	for name, title := range cases {
		t.Run(name, func(t *testing.T) {
			_, problems := Check(domain.StepDesign, fenced(questionWith("decision", title, "残す")))
			if len(problems) == 0 {
				t.Errorf("%q を受けてしまった", title)
			}
		})
	}
}

func TestQuestionAcceptsPlainWords(t *testing.T) {
	_, problems := Check(domain.StepDesign, fenced(questionWith("decision", "古い検索を残すか", "残す")))
	if len(problems) > 0 {
		t.Errorf("普通の文を断った: %v", problems)
	}
}

func TestAReplyAsksAtMostOneQuestionAtATime(t *testing.T) {
	one := questionWith("decision", "古い検索を残すか", "残す")
	second := strings.Replace(strings.TrimPrefix(one, `{"questions":[`), `"id":"q1"`, `"id":"q2"`, 1)
	two := strings.TrimSuffix(one, "]}") + "," + strings.TrimSuffix(second, "]}") + "]}"
	_, problems := Check(domain.StepDesign, fenced(two))
	if !strings.Contains(strings.Join(problems, "\n"), "questions は1回に1つにする（2 件）") {
		t.Errorf("問いを2つ受けた: %v", problems)
	}
}

func TestRepairQuestionNeedsTheRethinkChoice(t *testing.T) {
	_, problems := Check(domain.StepDesign, fenced(questionWith("repair", "穴をどう直すか", "残す")))
	if !strings.Contains(strings.Join(problems, "\n"), "作りを見直す") {
		t.Errorf("repair に見直しの選択肢が無いのに受けた: %v", problems)
	}
	_, problems = Check(domain.StepDesign, fenced(questionWith("repair", "穴をどう直すか", "作りを見直す")))
	if len(problems) > 0 {
		t.Errorf("見直しの選択肢があるのに断った: %v", problems)
	}
}

func TestQuestionChoiceRules(t *testing.T) {
	one := `{"questions":[{"id":"q1","kind":"decision","title":"残すか","premise":"前提","choices":[{"id":"Keep","label":"残す","effect":"変わらない"}],"recommended":"none","why":"小さい"}]}`
	_, problems := Check(domain.StepDesign, fenced(one))
	joined := strings.Join(problems, "\n")
	for _, want := range []string{"2〜5 件", "英小文字・数字・ハイフンだけ", "どれの id でもない"} {
		if !strings.Contains(joined, want) {
			t.Errorf("%q が無い: %v", want, problems)
		}
	}
}

func TestPropertyPlainProblemsNeverFlagKanaOnly(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		sentence := rapid.StringOfN(rapid.RuneFrom(nil, unicode.Hiragana), 1, 40, -1).Draw(t, "文")
		if problems := plainProblems("title", sentence); len(problems) > 0 {
			t.Fatalf("かなだけの文を断った: %v", problems)
		}
	})
}

func TestPropertyAHashInsideASentenceIsAlwaysCaught(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		hash := rapid.StringOfN(rapid.RuneFrom([]rune("0123456789abcdef")), 7, 40, -1).Draw(t, "ハッシュ")
		if !plainIsHash(hash) {
			t.Skip()
		}
		if len(plainProblems("title", "変更"+hash+"を戻すか")) == 0 {
			t.Fatalf("ハッシュ %s を見逃した", hash)
		}
	})
}

func TestPropertyCheckNeverPanicsAndEitherAcceptsOrExplains(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		body := rapid.String().Draw(t, "囲みの中身")
		id := rapid.SampledFrom(domain.StepIDs()).Draw(t, "ステップ")
		step, problems := Check(id, fenced(body))
		if (step == nil) == (len(problems) == 0) {
			t.Fatalf("受けるか断るかのどちらか1つにならない: %+v %v", step, problems)
		}
	})
}

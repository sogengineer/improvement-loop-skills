package reply

import (
	"regexp"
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

func languageDesign(more string) string {
	return fenced(`{"design":{"document":"/d","premises":[],` + more + `}}`)
}

func languageAsk(id, choices, recommended string) string {
	return fenced(`{"questions":[{"id":"q1","kind":"decision","title":"` + id + `","premise":"あ","choices":[` + choices + `],"recommended":"` + recommended + `","why":"い"}]}`)
}

func languageRequest(id, more string) string {
	return `{"id":"` + id + `","title":"t","source":"human","score":1,` + more + `}`
}

func TestEveryRefusalIsInTheLanguageOfTheLoop(t *testing.T) {
	japanese := regexp.MustCompile(`[\p{Hiragana}\p{Katakana}\p{Han}、。「」（）・／〜]`)
	two := `{"id":"a","label":"う","effect":"え"},{"id":"b","label":"お","effect":"か"}`
	long := `"theme":"t","why":"w","branch":"`
	for _, c := range []struct {
		step  domain.StepID
		reply string
		want  string
	}{
		{"nothing", "", "ステップ nothing は契約に無い"},
		{domain.StepDesign, "x", "返答に loop-result の囲みが無い（囲みの始まりの行は ```loop-result、終わりの行は ``` にする。<loop-result> のタグは読まない）"},
		{domain.StepDesign, fenced(`[]`), "loop-result の囲みが JSON のオブジェクトでない"},
		{domain.StepDesign, fenced(`{}`), "返答に design の欄が無い（人に問うときは questions だけでもよい）"},
		{domain.StepRetro, fenced(`{"x":1,"retro":{"metrics":"m","review":"r"}}`), "返答に契約に無いキー [x] がある（retro の返答は retro と questions だけ）"},
		{domain.StepDesign, languageDesign(`"criteria":[],"slices":[]`), "design.criteria に受け入れの条件が1つ以上要る\ndesign.slices にスライスが1つ以上要る"},
		{domain.StepDesign, languageDesign(`"criteria":[{"id":"c","text":"t","verify":"v"}],"slices":[{"id":"s","title":"t","files":[],"needs":["n"],"criteria":["d"]}]`),
			"design.slices[0].criteria の d が design.criteria に無い\ndesign.slices[0].needs の n が、ほかのスライスの id でない"},
		{domain.StepDesign, languageDesign(`"criteria":1,"slices":[],"schema_change":2,"y":1,"z":1`),
			"design に契約に無いキー y・z がある\ndesign.criteria は配列にする\ndesign.schema_change は true か false にする（返答は 2）"},
		{domain.StepDesign, languageDesign(`"criteria":[{"id":"c","text":"t","verify":""},{"id":"c","text":3},4],"slices":[]`),
			"design.criteria[0].verify が空\ndesign.criteria[1].text は文字列にする（返答は 3）\ndesign.criteria[1].verify が無い\ndesign.criteria[2] はオブジェクトにする\ndesign.criteria の id が重複: c"},
		{domain.StepAccept, fenced(`{"accept":{"criteria":[{"id":"c","verdict":"met"}]}}`),
			"accept.pull_body が要る（全部の条件が met なら、PR の本文を「PR の本文を書く場所」に書き、その場所を返す）\naccept.criteria[0].evidence が要る（met は証拠の場所を書く）"},
		{domain.StepAccept, fenced(`{"accept":{"criteria":[{"id":"c","verdict":"x"}]}}`), `accept.criteria[0].verdict は met／unmet／unverifiable のどれか（返答は "x"）`},
		{domain.StepImplement, fenced(`{"implement":{"handoff":{"files":[],"criteria_met":[]},"replies":[{"finding":"f","action":"rebutted","evidence":""}]}}`),
			"implement.replies[0].evidence が要る（退けるときは証拠を書く）"},
		{domain.StepIntake, fenced(`{"intake":{"requests":[{"id":"a","title":"t","source":"ai","score":"1","verdict":"defer"}]}}`), `intake.requests[0].score は整数にする（返答は "1"）`},
		{domain.StepIntake, fenced(`{"intake":{"requests":[` + languageRequest("a", `"verdict":"adopt"`) + `,` + languageRequest("b", `"verdict":"defer"`) + `]}}`),
			"intake.requests[0].theme が要る（採るときはテーマの名を書く）\nintake.requests[0].why が要る（採るときは、誰が・どの場面で・何に困り、どうなればよいかと根拠の場所を書く）\n" +
				"intake.requests[0].branch が要る（採るときは PR のブランチ名を英語で書く。例 tell-user-save-failed）\nintake.requests[1].reconsider_when が要る（見送りは再び扱う条件を書く）"},
		{domain.StepIntake, fenced(`{"intake":{"requests":[` + languageRequest("a", `"verdict":"adopt",`+long+`Bad"`) + `,` + languageRequest("b", `"verdict":"adopt",`+long+`add-x"`) + `,` +
			languageRequest("c", `"verdict":"adopt","why":"w","theme":"u","branch":"add-x"`) + `]}}`),
			"intake.requests[0].branch \"Bad\" は、小文字の英数の語を - で2〜6個つなぎ、全体で50字までにする（先頭は英字。例 tell-user-save-failed）\n" +
				"intake.requests[1].branch は、同じテーマの要求と同じ Bad にする\nintake.requests[2].branch \"add-x\" は別のテーマ t が使っている。テーマごとに違う名にする"},
		{domain.StepDesign, languageAsk("き", `{"id":"A","label":"う","effect":"え"}`, "z"),
			"questions[0].choices は 2〜5 件にする（1 件）\nquestions[0].choices[0].id は英小文字・数字・ハイフンだけにする\nquestions[0].recommended が choices のどれの id でもない"},
		{domain.StepDesign, languageAsk("` /tmp 1f0c3de #12", two, "a"), "questions[0].title にコードの囲み「`」がある（人が読む文には普通の言葉で書く）\n" +
			"questions[0].title にパス「/tmp」がある（人が読む文には普通の言葉で書く）\nquestions[0].title にハッシュ「1f0c3de」がある（人が読む文には普通の言葉で書く）\n" +
			"questions[0].title に番号の記号「#12」がある（人が読む文には普通の言葉で書く）"},
		{domain.StepDesign, strings.Replace(languageAsk("き", two, "a"), "decision", "repair", 1), "questions[0] は repair なので、label が「作りを見直す」の選択肢が要る"},
		{domain.StepDesign, languageDesign(`"criteria":[{"id":"c","text":"t","verify":"v"}],"slices":[{"id":"s","title":"t","files":[],"criteria":[]}]`), "design.document は /e にする（設計書もこの場所に書く。返答は /d）"},
		{domain.StepAccept, fenced(`{"accept":{"criteria":[{"id":"c","verdict":"met","evidence":"e"}],"pull_body":"/c"}}`), "accept.pull_body は /b にする（本文もこの場所に書く。返答は /c）"},
	} {
		_, ja := CheckAt("/e", "/b", message.Japanese)(c.step, c.reply)
		if got := strings.Join(ja, "\n"); got != c.want {
			t.Errorf("日本語の断りが変わった:\n%s\n期待:\n%s", got, c.want)
		}
		_, en := CheckAt("/e", "/b", message.English)(c.step, c.reply)
		if got := strings.Join(en, "\n"); len(en) != len(ja) || japanese.MatchString(got) {
			t.Errorf("英語の断りが %d 件（日本語は %d 件）か、日本語が残る:\n%s", len(en), len(ja), got)
		}
	}
}

func TestARefusalOfSeveralQuestionsOrBrokenJSONIsInTheLanguageOfTheLoop(t *testing.T) {
	question := func(id, title string) string {
		return `{"id":"` + id + `","kind":"decision","title":"` + title + `","premise":"p","choices":[{"id":"a","label":"l","effect":"e"},{"id":"b","label":"m","effect":"f"}],"recommended":"a","why":"w"}`
	}
	for want, reply := range map[string]string{
		"The loop-result block cannot be read as JSON: ":              fenced(`{`),
		"Ask one question at a time in questions (there are 2). One ": fenced(`{"questions":[` + question("q1", "Ship now?") + `,` + question("q2", "Ship later?") + `]}`),
		"questions[0].title contains a file name: main.go (write ":    fenced(`{"questions":[` + question("q1", "Remove main.go now?") + `]}`),
	} {
		if _, problems := CheckEnglish(domain.StepDesign, reply); len(problems) != 1 || !strings.HasPrefix(problems[0], want) {
			t.Errorf("%q（期待 %q）", problems, want)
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

package reply

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

const checkSamplePath = "../../interface/contractcli/testdata/contract.json"

type checkOutcomeSample struct {
	Step   string          `json:"step"`
	Reason string          `json:"reason"`
	Result json.RawMessage `json:"result"`
}

func checkReadSamples(t *testing.T) []checkOutcomeSample {
	t.Helper()
	raw, err := os.ReadFile(checkSamplePath)
	if err != nil {
		t.Fatalf("契約の見本を読めない: %v", err)
	}
	var sheet struct {
		Outcomes []checkOutcomeSample `json:"outcome_samples"`
	}
	if err := json.Unmarshal(raw, &sheet); err != nil {
		t.Fatalf("契約の見本が JSON でない: %v", err)
	}
	return sheet.Outcomes
}

func TestCheckAcceptsEverySampleResultOfTheContract(t *testing.T) {
	seen := map[string]bool{}
	for _, sample := range checkReadSamples(t) {
		if len(sample.Result) == 0 {
			continue
		}
		seen[sample.Step] = true
		step, problems := Check(domain.StepID(sample.Step), fenced(string(sample.Result)))
		if len(problems) > 0 || step == nil {
			t.Errorf("%s の見本の結果を断った: %v", sample.Step, problems)
		}
	}
	for _, id := range domain.StepIDs() {
		if !seen[string(id)] {
			t.Errorf("契約の見本に %s の結果が無い", id)
		}
	}
}

func TestCheckKeepsTheAgentFieldsAndDecodesTheStep(t *testing.T) {
	step, problems := Check(domain.StepReview, fenced(`{"review":{"findings":[{"id":"f1","severity":"high","location":"a.go:3","evidence":"落ちる","text":"空で落ちる"}]}}`))
	if len(problems) > 0 {
		t.Fatalf("断られた: %v", problems)
	}
	if step.Review == nil || len(step.Review.Findings) != 1 || step.Review.Findings[0].Severity != "high" {
		t.Errorf("指摘が結果の形へ写っていない: %+v", step.Review)
	}
}

func TestCheckTakesAFindingWithAndWithoutTheCriterionItFails(t *testing.T) {
	step, problems := Check(domain.StepReview, fenced(`{"review":{"findings":[`+checkFinding("f1")+`,{"id":"f2","severity":"low","location":"a.go:2","evidence":"e","text":"t","criterion":"c1"}]}}`))
	if len(problems) > 0 {
		t.Fatalf("断られた: %v", problems)
	}
	if got := step.Review.Findings; got[0].Criterion != "" || got[1].Criterion != "c1" {
		t.Errorf("条件の ID が写っていない: %+v", got)
	}
}

func TestCheckTakesTheRemediatedPull(t *testing.T) {
	step, problems := Check(domain.StepIntake, fenced(`{"intake":{"requests":[{"id":"r","title":"t","source":"human","score":1,"verdict":"adopt","theme":"u","branch":"add-u","why":"w","remediates":7}]}}`))
	if len(problems) > 0 || step.Intake == nil || step.Intake.Requests[0].Remediates != 7 {
		t.Fatalf("直す元の PR を受けていない: %v %+v", problems, step)
	}
}

type checkRefusal struct {
	name  string
	id    domain.StepID
	reply string
	want  string
}

func TestCheckRefuses(t *testing.T) {
	cases := []checkRefusal{
		{"囲みが無い", domain.StepIntake, "できました", "loop-result の囲みが無い"},
		{"JSON でない", domain.StepIntake, fenced("{"), "JSON として読めない"},
		{"配列", domain.StepIntake, fenced("[]"), "オブジェクトでない"},
		{"別のステップの欄", domain.StepReview, fenced(`{"accept":{"criteria":[]}}`), "契約に無いキー"},
		{"自分の欄が無い", domain.StepReview, fenced(`{}`), "review の欄が無い"},
		{"深刻度の値", domain.StepReview, fenced(`{"review":{"findings":[{"id":"f1","severity":"critical","location":"a","evidence":"e","text":"t"}]}}`), "high／medium／low"},
		{"指摘の id が重なる", domain.StepReview, fenced(`{"review":{"findings":[` + checkFinding("f1") + `,` + checkFinding("f1") + `]}}`), "重複"},
		{"契約に無い欄", domain.StepAccept, fenced(`{"accept":{"criteria":[],"extra":1}}`), "契約に無いキー extra"},
		{"met に証拠が無い", domain.StepAccept, fenced(`{"accept":{"criteria":[{"id":"c1","verdict":"met"}]}}`), "evidence が要る"},
		{"採るのにテーマが無い", domain.StepIntake, fenced(`{"intake":{"requests":[{"id":"r","title":"t","source":"ai","score":1,"verdict":"adopt"}]}}`), "theme が要る"},
		{"見送りに条件が無い", domain.StepIntake, fenced(`{"intake":{"requests":[{"id":"r","title":"t","source":"ai","score":1,"verdict":"defer"}]}}`), "reconsider_when が要る"},
		{"直す元の PR を古い名で書いた", domain.StepIntake, fenced(`{"intake":{"requests":[{"id":"r","title":"t","source":"ai","score":1,"verdict":"adopt","theme":"u","fixes":7}]}}`), "契約に無いキー fixes"},
		{"小数の点数", domain.StepIntake, fenced(`{"intake":{"requests":[{"id":"r","title":"t","source":"ai","score":1.5,"verdict":"defer","reconsider_when":"後"}]}}`), "整数"},
		{"退けるのに証拠が無い", domain.StepImplement, fenced(`{"implement":{"handoff":{"files":[],"criteria_met":[]},"replies":[{"finding":"f1","action":"rebutted","evidence":""}]}}`), "証拠を書く"},
		{"受け渡しが無い", domain.StepImplement, fenced(`{"implement":{}}`), "implement.handoff が無い"},
		{"知らないステップ", domain.StepID("nothing"), fenced(`{}`), "契約に無い"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			step, problems := Check(c.id, c.reply)
			if step != nil || len(problems) == 0 {
				t.Fatalf("受けてしまった: %+v", step)
			}
			if !strings.Contains(strings.Join(problems, "\n"), c.want) {
				t.Errorf("文に %q が無い: %v", c.want, problems)
			}
		})
	}
}

func TestATaggedReplyIsRefusedWithTheRealFenceLines(t *testing.T) {
	_, problems := Check(domain.StepReview, "<loop-result>\n{\"review\":{\"findings\":[]}}\n</loop-result>")
	if len(problems) != 1 || !strings.Contains(problems[0], "loop-result の囲みが無い") || !strings.Contains(problems[0], "```loop-result") || !strings.Contains(problems[0], "終わりの行は ```") {
		t.Fatalf("直し方が分からない: %q", problems)
	}
}

func TestCheckAtTakesOnlyTheGivenDesignDocument(t *testing.T) {
	const want = "/Users/someone/agent-reports/a-project-name-that-is-rather-long-loop-core-13/r12-r12------------------------------0123456789-design.md"
	check := CheckAt(want, "/loop/pull-body.md", message.Japanese)
	design := func(document string) string {
		return fenced(`{"design":{"document":"` + document + `","premises":[],"criteria":[{"id":"c1","text":"t","verify":"v"}],"slices":[{"id":"s1","title":"s","files":["a.go"],"criteria":["c1"]}]}}`)
	}
	if step, problems := check(domain.StepDesign, design(want)); len(problems) > 0 || step.Design.Document != want {
		t.Fatalf("渡した場所を断った: %v", problems)
	}
	step, problems := check(domain.StepDesign, design("docs/design.md"))
	if step != nil || !strings.Contains(strings.Join(problems, "\n"), want) {
		t.Fatalf("違う場所を、場所を示して断っていない: %v %+v", problems, step)
	}
	if _, problems := check(domain.StepReview, fenced(`{"review":{"findings":[]}}`)); len(problems) > 0 {
		t.Fatalf("設計でないステップを断った: %v", problems)
	}
}

func TestAcceptNeedsThePullBodyAtTheGivenPlaceWhenEveryCriterionIsMet(t *testing.T) {
	check := CheckAt("/loop/design.md", "/loop/pull-body.md", message.Japanese)
	accept := func(verdict, body string) string {
		return fenced(`{"accept":{"criteria":[{"id":"c1","verdict":"` + verdict + `","evidence":"e.txt"}]` + body + `}}`)
	}
	for reply, want := range map[string]string{
		accept("met", ""): "accept.pull_body が要る",
		accept("met", `,"pull_body":"docs/body.md"`):       "/loop/pull-body.md にする",
		accept("met", `,"pull_body":"/loop/pull-body.md"`): "",
		accept("unmet", ""):                                "",
	} {
		_, problems := check(domain.StepAccept, reply)
		if got := strings.Join(problems, "\n"); (want == "") != (got == "") || !strings.Contains(got, want) {
			t.Errorf("%s\n%q", reply, got)
		}
	}
}

func checkFinding(id string) string {
	return `{"id":"` + id + `","severity":"low","location":"a.go:1","evidence":"e","text":"t"}`
}

// WHY: DB の形の承認は人の答えを知る通過判定が見る。返答の契約が問いを求めると、承認の後に問いなしで出し直した設計まで断る
func TestCheckDesignNeedsReferencesAndLeavesTheSchemaApprovalToTheGate(t *testing.T) {
	const slices = `"slices":[{"id":"s1","title":"索引","files":["a.go"],"criteria":["c9"]}]`
	reply := fenced(`{"design":{"document":"d.md","premises":[],"criteria":[{"id":"c1","text":"速い","verify":"計測"}],` + slices + `,"schema_change":true}}`)
	_, problems := Check(domain.StepDesign, reply)
	joined := strings.Join(problems, "\n")
	if !strings.Contains(joined, "c9 が design.criteria に無い") || strings.Contains(joined, "schema_change") {
		t.Errorf("問題 %v", problems)
	}
}

func TestCheckLetsAnswerOnlyReplyThroughWhenAsking(t *testing.T) {
	question := `{"id":"q1","kind":"decision","title":"古い検索を残すか","premise":"2つの画面が古い検索を使っている","choices":[{"id":"keep","label":"残す","effect":"画面は変わらない"},{"id":"drop","label":"消す","effect":"2つの画面を直す"}],"recommended":"keep","why":"直す範囲が小さい"}`
	step, problems := Check(domain.StepDesign, fenced(`{"questions":[`+question+`]}`))
	if len(problems) > 0 || step.Design != nil || len(step.Questions) != 1 {
		t.Fatalf("問いだけの返答を受けられない: %v %+v", problems, step)
	}
	_, problems = Check(domain.StepDesign, fenced(`{"questions":[]}`))
	if len(problems) == 0 {
		t.Error("空の questions は問いにならない。design の欄が無いまま受けてしまった")
	}
}

func TestEngineStepsTakeCollectedFieldsAsShapeOnly(t *testing.T) {
	_, problems := Check(domain.StepCheck, fenced(`{"check":{"tree":"abc","passed":"yes"}}`))
	if len(problems) == 0 {
		t.Error("passed が真偽でないのに受けた")
	}
	step, problems := Check(domain.StepPublish, fenced(`{"publish":{}}`))
	if len(problems) > 0 || step.Publish == nil {
		t.Errorf("欄が全部エンジンの集める物なので、空でも受ける: %v", problems)
	}
}

func TestAReplyIsReadableOnlyWhenAJSONObjectCanBeTakenOut(t *testing.T) {
	for reply, want := range map[string]bool{
		"返事の本文だけ":                             false,
		"<loop-result>{}</loop-result>":       false,
		"```loop-result\n{\"review\":\n```":   false,
		"```loop-result\n[1]\n```":            false,
		"```loop-result\n{\"review\":1}\n```": true,
		fenced(`{"unknown":true}`):            true,
		"":                                    false,
	} {
		if got := ExtractReadable(reply); got != want {
			t.Errorf("%q: %v（期待 %v）", reply, got, want)
		}
	}
}

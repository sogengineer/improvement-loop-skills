package brief

import (
	"errors"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

type fakeTemplates struct {
	texts map[string]string
}

func (f fakeTemplates) Text(name string) (string, error) {
	text, ok := f.texts[name]
	if !ok {
		return "", errors.New("雛形が無い")
	}
	return text, nil
}

func simpleTemplates() fakeTemplates {
	return fakeTemplates{texts: map[string]string{
		"common":    "{{step}}/{{round}}/{{attempt}}\n{{#answers}}答え:\n{{answers}}\n{{/answers}}{{#handoff}}受け渡し:{{handoff}}\n{{/handoff}}{{#redo}}やり直し:\n{{redo}}\n{{/redo}}{{#decisions}}決定:{{decisions}}\n{{/decisions}}形:{{reply_shape}}\n置き場:{{reply_path}}\n",
		"intake":    "仕事:{{inputs}}\n",
		"design":    "{{#theme}}テーマ{{theme}}{{/theme}}\n",
		"implement": "仕事:{{task}}/{{inputs}}\n{{#slice}}スライス{{slice}}{{/slice}}\n",
		"review":    "r\n", "accept": "a\n", "retro": "t\n", "principles": "p\n",
	}}
}

func baseInputs() Inputs {
	return Inputs{Templates: simpleTemplates(), Round: 1, Attempt: 1, ReplyPath: "out/reply.md", Documents: "設計の節"}
}

func TestRenderPicksTheStepTemplateAndFillsTheSlots(t *testing.T) {
	text, err := Render(domain.StepIntake, baseInputs())
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"intake/1/1", "仕事:設計の節", "置き場:out/reply.md", `"requests"`} {
		if !strings.Contains(text, want) {
			t.Errorf("%q が無い:\n%s", want, text)
		}
	}
	if strings.Contains(text, "答え:") || strings.Contains(text, "受け渡し:") || strings.Contains(text, "決定:") || strings.Contains(text, "やり直し:") {
		t.Errorf("無い入力の節が残っている:\n%s", text)
	}
}

func TestRenderPutsOnlyAnswersHandoffDecisionsAndRedoReasonsWhenGiven(t *testing.T) {
	in := baseInputs()
	in.Answers = []result.Answer{{Question: "q1", Choice: "keep", Text: "古い検索は残す"}}
	in.Handoff = "前の試行は a.go まで"
	in.Decisions = "決定 A: 型は共有しない"
	in.Redo = []string{"受け入れの条件 c2 を満たさない"}
	text, err := Render(domain.StepIntake, in)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"- q1: keep（古い検索は残す）", "受け渡し:前の試行は a.go まで", "決定:決定 A", "- 受け入れの条件 c2"} {
		if !strings.Contains(text, want) {
			t.Errorf("%q が無い:\n%s", want, text)
		}
	}
}

func TestRenderAllowsTheTaskOnlyForImplement(t *testing.T) {
	in := baseInputs()
	if _, err := Render(domain.StepImplement, in); err == nil {
		t.Error("implement に今回の仕事が無いのに作れた")
	}
	in.Task = "検査が落ちたので直す"
	text, err := Render(domain.StepImplement, in)
	if err != nil || !strings.Contains(text, "仕事:検査が落ちたので直す/設計の節") {
		t.Errorf("implement の依頼文: %v\n%s", err, text)
	}
	if _, err := Render(domain.StepReview, in); err == nil {
		t.Error("review の依頼文の仕事を差し替えられた")
	}
}

func TestAnInvertedSectionIsKeptOnlyWithoutTheValue(t *testing.T) {
	for slice, want := range map[string]bool{"": true, "s1": false} {
		in := baseInputs()
		in.Task, in.Slice = "直す", slice
		in.Templates = fakeTemplates{texts: map[string]string{"common": "", "principles": "", "implement": "{{task}}{{^slice}}全体の直し{{/slice}}"}}
		text, err := Render(domain.StepImplement, in)
		if err != nil || strings.Contains(text, "全体の直し") != want {
			t.Errorf("スライス %q: %v\n%s", slice, err, text)
		}
	}
}

func TestRenderRefusesEngineStepsAndBrokenInputs(t *testing.T) {
	for _, id := range []domain.StepID{domain.StepCheck, domain.StepPublish, domain.StepID("nothing")} {
		if _, err := Render(id, baseInputs()); err == nil {
			t.Errorf("%s の依頼文を作れた", id)
		}
	}
	for name, mutate := range map[string]func(*Inputs){
		"雛形の置き場": func(in *Inputs) { in.Templates = nil },
		"周":      func(in *Inputs) { in.Round = 0 },
		"試行":     func(in *Inputs) { in.Attempt = 0 },
		"返答の置き場": func(in *Inputs) { in.ReplyPath = "" },
		"雛形が無い":  func(in *Inputs) { in.Templates = fakeTemplates{texts: map[string]string{}} },
		"知らない口": func(in *Inputs) {
			in.Templates = fakeTemplates{texts: map[string]string{"common": "{{nothing}}", "intake": ""}}
		},
		"閉じ違い": func(in *Inputs) {
			in.Templates = fakeTemplates{texts: map[string]string{"common": "{{#redo}}x{{/answers}}", "intake": ""}}
		},
		"知らない節": func(in *Inputs) {
			in.Templates = fakeTemplates{texts: map[string]string{"common": "{{#nothing}}x{{/nothing}}", "intake": ""}}
		},
	} {
		in := baseInputs()
		mutate(&in)
		if _, err := Render(domain.StepIntake, in); err == nil {
			t.Errorf("%s が壊れているのに作れた", name)
		}
	}
}

func TestPropertyNoSlotMarkIsLeftAndValuesAreNotReread(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		handoff := rapid.String().Draw(t, "受け渡し")
		in := baseInputs()
		in.Handoff = handoff
		text, err := Render(domain.StepDesign, in)
		if err != nil {
			t.Fatal(err)
		}
		withoutValue := strings.Replace(text, handoff, "", 1)
		if strings.Contains(withoutValue, "{{") && !strings.Contains(handoff, "{{") {
			t.Fatalf("差し込み口が残った:\n%s", text)
		}
		if strings.TrimSpace(handoff) != "" && !strings.Contains(text, handoff) {
			t.Fatalf("受け渡しが入っていない")
		}
	})
}

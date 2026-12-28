//declscope:namespace question

package reply

import (
	"encoding/json"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func goodQuestion() map[string]any {
	return map[string]any{"id": "q1", "kind": "decision", "title": "古い検索を残すか", "premise": "前提", "recommended": "keep", "why": "小さい",
		"choices": []any{map[string]any{"id": "keep", "label": "残す", "effect": "変わらない"}, map[string]any{"id": "drop", "label": "消す", "effect": "直す"}}}
}

func questionReply(q map[string]any) string {
	raw, err := json.Marshal(map[string]any{"questions": []any{q}})
	if err != nil {
		panic(err)
	}
	return fenced(string(raw))
}

func TestAQuestionWithASymbolInAHumanFieldIsRefusedNamingTheWordAndPlainWordsPass(t *testing.T) {
	symbols := []string{"S4", "AC3", "retry_count", "main.go", "#12", "src/app", "1f0c3de", "/Users/me"}
	rapid.Check(t, func(rt *rapid.T) {
		q := goodQuestion()
		field := rapid.SampledFrom([]string{"title", "premise", "why", "choice-label", "choice-effect"}).Draw(rt, "field")
		word := rapid.SampledFrom(symbols).Draw(rt, "word")
		plain := rapid.SampledFrom([]string{"古い検索を消すか", "前提を確かめる", "小さく直す"}).Draw(rt, "plain")
		insert := rapid.Bool().Draw(rt, "insert")
		text := plain
		if insert {
			text = plain + word + "を"
		}
		switch field {
		case "choice-label":
			q["choices"].([]any)[0].(map[string]any)["label"] = text
		case "choice-effect":
			q["choices"].([]any)[0].(map[string]any)["effect"] = text
		default:
			q[field] = text
		}
		_, problems := Check(domain.StepDesign, questionReply(q))
		joined := strings.Join(problems, "\n")
		switch {
		case insert && !strings.Contains(joined, strings.TrimPrefix(word, "/")):
			rt.Fatalf("%s の記号 %q を断らない・名指さない: %v", field, word, problems)
		case !insert && len(problems) > 0:
			rt.Fatalf("普通の語だけの %s を断った: %v", field, problems)
		}
	})
}

func TestAQuestionWithAMissingOrEmptyFieldIsRefusedNamingTheFieldAndACompleteOneIsAccepted(t *testing.T) {
	fields := []string{"id", "kind", "title", "premise", "choices", "recommended", "why"}
	rapid.Check(t, func(rt *rapid.T) {
		q := goodQuestion()
		field := rapid.SampledFrom(append([]string{""}, fields...)).Draw(rt, "field")
		mode := rapid.SampledFrom([]string{"missing", "empty"}).Draw(rt, "mode")
		if field != "" {
			switch {
			case mode == "missing":
				delete(q, field)
			case field == "choices":
				q[field] = []any{}
			default:
				q[field] = ""
			}
		}
		_, problems := Check(domain.StepDesign, questionReply(q))
		joined := strings.Join(problems, "\n")
		switch {
		case field == "" && len(problems) > 0:
			rt.Fatalf("そろった問いを断った: %v", problems)
		case field != "" && !strings.Contains(joined, field):
			rt.Fatalf("欄 %s（%s）の欠けを名指して断らない: %v", field, mode, problems)
		}
	})
}

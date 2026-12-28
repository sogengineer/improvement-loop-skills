package reply

import (
	"encoding/json"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func TestALongReplyIsTakenWholeInsteadOfRefused(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		long := func(name string) string {
			return strings.Repeat("あ", rapid.IntRange(1, 1200).Draw(rt, name))
		}
		location, evidence, text := long("場所"), long("証拠"), long("文")
		raw, err := json.Marshal(map[string]any{"review": map[string]any{"findings": []any{
			map[string]any{"id": "f1", "severity": "high", "location": location, "evidence": evidence, "text": text}}}})
		if err != nil {
			rt.Fatal(err)
		}
		step, problems := Check(domain.StepReview, fenced(string(raw)))
		if len(problems) > 0 {
			rt.Fatalf("字数だけで断った: %v", problems)
		}
		if f := step.Review.Findings[0]; f.Location != location || f.Evidence != evidence || f.Text != text {
			rt.Fatal("長い文が欠けた")
		}
	})
}

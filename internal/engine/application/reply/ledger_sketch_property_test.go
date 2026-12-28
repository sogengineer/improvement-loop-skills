//declscope:core

package reply

import (
	"fmt"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

// WHY: 見本の欄ごとの字数の上限を、確かめる側の表（node.max）から引く。エンジンが集める欄は見本に出ないので数えない
func sketchLimits(n node, out []string) []string {
	if n.kind == kindList {
		return sketchLimits(*n.item, out)
	}
	for _, f := range n.fields {
		if f.engine {
			continue
		}
		shape := f.shape
		if shape.kind == kindList {
			shape = *shape.item
		}
		if shape.kind == kindText || shape.kind == kindWords {
			out = append(out, fmt.Sprintf("%q: %s文字列（%d字まで）", f.key, map[bool]string{true: "[ "}[f.shape.kind == kindList], shape.max))
		}
		out = sketchLimits(f.shape, out)
	}
	return out
}

func TestLedgerPSketch01(t *testing.T) {
	t.Log("P-SKETCH-01")
	rapid.Check(t, func(r *rapid.T) {
		id := rapid.SampledFrom(domain.StepIDs()).Draw(r, "step")
		known, _ := shapeOf(id)
		text, _ := Sketch(id)
		limits := sketchLimits(object(required(string(id), known.body), required("questions", questionsNode())), nil)
		want := rapid.SampledFrom(limits).Draw(r, "field")
		if !strings.Contains(strings.ReplaceAll(text, `"?: `, `": `), want) {
			r.Fatalf("%s の見本に %s が無い:\n%s", id, want, text)
		}
	})
}

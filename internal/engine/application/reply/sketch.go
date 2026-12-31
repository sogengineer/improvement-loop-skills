package reply

import (
	"fmt"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

const sketchIndentUnit = "  "

func Sketch(id domain.StepID) (string, bool) {
	return sketchReply(id, questionsNode(), shapeFormalOff, false)
}

func SketchIn(id domain.StepID, language message.Language, opts ...ShapeGrowthOption) (string, bool) {
	if language != message.English && !shapeGrowthWanted(opts) {
		return Sketch(id)
	}
	questions := questionsNode()
	if language == message.English {
		questions = questionStretched(questions)
	}
	return sketchReply(id, questions, shapeFormalOff, shapeGrowthWanted(opts))
}

func SketchFormalIn(id domain.StepID, language message.Language, opts ...ShapeGrowthOption) (string, bool) {
	questions := questionsNode()
	if language == message.English {
		questions = questionStretched(questions)
	}
	return sketchReply(id, questions, shapeFormalAsked, shapeGrowthWanted(opts))
}

func sketchReply(id domain.StepID, questions node, formal shapeFormalMode, growth bool) (string, bool) {
	known, ok := shapeFormalOf(id, formal)
	if !ok {
		return "", false
	}
	known = shapeGrowthOf(known, id, growth)
	lines := []string{
		"{",
		sketchIndentUnit + `"` + string(id) + `": ` + sketchNode(known.body, 1) + ",",
		sketchIndentUnit + `"questions"?: ` + sketchNode(questions, 1),
		"}",
	}
	return strings.Join(lines, "\n"), true
}

func sketchNode(n node, depth int) string {
	switch n.kind {
	case kindText, kindWords:
		return fmt.Sprintf("文字列（%d字まで）", n.max) + n.hint
	case kindInt:
		return "整数"
	case kindBool:
		return "true か false"
	case kindEnum:
		quoted := make([]string, len(n.values))
		for i, v := range n.values {
			quoted[i] = `"` + v + `"`
		}
		return strings.Join(quoted, " | ")
	case kindList:
		return "[ " + sketchNode(*n.item, depth) + ", … ]"
	}
	return sketchObject(n, depth)
}

func sketchObject(n node, depth int) string {
	pad := strings.Repeat(sketchIndentUnit, depth+1)
	lines := []string{"{"}
	for _, f := range n.fields {
		if f.engine {
			continue
		}
		key := `"` + f.key + `"`
		if f.optional {
			key += "?"
		}
		lines = append(lines, pad+key+": "+sketchNode(f.shape, depth+1)+",")
	}
	lines = append(lines, strings.Repeat(sketchIndentUnit, depth)+"}")
	return strings.Join(lines, "\n")
}

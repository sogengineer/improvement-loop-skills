//declscope:core
//declscope:shared

package reply

import (
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

type shape struct {
	body  node
	rules func(body map[string]any, asking bool) []message.Text
}

func shapeOf(id domain.StepID) (shape, bool) {
	switch id {
	case domain.StepIntake:
		return shapeIntake(), true
	case domain.StepDesign:
		return shapeDesign(), true
	case domain.StepImplement:
		return shapeImplement(), true
	case domain.StepCheck:
		return shapeCheck(), true
	case domain.StepReview:
		return shapeReview(), true
	case domain.StepAccept:
		return shapeAccept(), true
	case domain.StepPublish:
		return shapePublish(), true
	case domain.StepRetro:
		return shapeRetro(), true
	}
	return shape{}, false
}

func rowsOf(body map[string]any, key string) []map[string]any {
	elements, _ := body[key].([]any)
	rows := make([]map[string]any, 0, len(elements))
	for _, element := range elements {
		if row, ok := element.(map[string]any); ok {
			rows = append(rows, row)
		}
	}
	return rows
}

func idsOf(body map[string]any, key string) map[string]bool {
	ids := map[string]bool{}
	for _, row := range rowsOf(body, key) {
		if id, ok := row["id"].(string); ok {
			ids[id] = true
		}
	}
	return ids
}

func stringsOf(v any) []string {
	elements, _ := v.([]any)
	out := make([]string, 0, len(elements))
	for _, element := range elements {
		if s, ok := element.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func filled(v any) bool {
	s, ok := v.(string)
	return ok && strings.TrimSpace(s) != ""
}

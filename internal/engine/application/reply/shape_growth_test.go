package reply

import (
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

const shapeGrowthDesign = "```loop-result\n" + `{"design":{"document":"d","premises":[],"criteria":[{"id":"a","text":"t","verify":"v"}],` +
	`"slices":[{"id":"s","title":"t","files":["a.go"],"criteria":["a"]}]GROWTH}}` + "\n```"

func TestTheGrowthFieldExistsOnlyWhenTheBudgetCommandIsSet(t *testing.T) {
	with := strings.Replace(shapeGrowthDesign, "GROWTH", `,"growth":[{"id":"lines","amount":3}]`, 1)
	empty := strings.Replace(shapeGrowthDesign, "GROWTH", `,"growth":[]`, 1)
	without := strings.Replace(shapeGrowthDesign, "GROWTH", "", 1)
	asked := CheckAt("d", "", message.Japanese, ShapeGrowthAsked)
	for name, body := range map[string]string{"ある": with, "空の並び": empty, "無い": without} {
		step, problems := asked(domain.StepDesign, body)
		if len(problems) != 0 || (step.Design.Growth == nil) != (name == "無い") {
			t.Errorf("%s: %v %+v", name, problems, step)
		}
	}
	if _, problems := CheckAt("d", "", message.Japanese)(domain.StepDesign, with); len(problems) == 0 {
		t.Error("設定の無いループで growth を受けた")
	}
	if _, problems := asked(domain.StepDesign, strings.Replace(with, `"amount":3`, `"amount":"3"`, 1)); len(problems) == 0 {
		t.Error("整数でない amount を受けた")
	}
}

func TestTheSketchHasTheGrowthFieldOnlyWhenAsked(t *testing.T) {
	for _, l := range []message.Language{message.Japanese, message.English} {
		plain, _ := SketchIn(domain.StepDesign, l)
		asked, _ := SketchIn(domain.StepDesign, l, ShapeGrowthAsked)
		formal, _ := SketchFormalIn(domain.StepDesign, l, ShapeGrowthAsked)
		if strings.Contains(plain, "growth") || !strings.Contains(asked, `"growth"?`) || !strings.Contains(formal, `"growth"?`) {
			t.Errorf("%s:\n%s\n%s", l, plain, asked)
		}
		implement, _ := SketchIn(domain.StepImplement, l, ShapeGrowthAsked)
		if strings.Contains(implement, "growth") {
			t.Errorf("設計でないステップに growth が出た")
		}
	}
	if plain, _ := Sketch(domain.StepDesign); strings.Contains(plain, "growth") {
		t.Error("見本に growth が出た")
	}
}

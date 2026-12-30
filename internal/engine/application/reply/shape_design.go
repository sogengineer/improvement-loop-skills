// WHY: DB の形の問いをここで求めると、承認の後に問いなしで出し直した設計まで断る
package reply

import (
	"fmt"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

//declscope:shared
func shapeDesign() shape {
	return shape{
		body: object(
			required("document", prose(longMax)),
			required("premises", listOf(object(
				required("claim", prose(longMax)),
				optional("miss", oneOf("purpose", "citation"))))),
			required("criteria", listOfObjects("id",
				required("id", prose(shortMax)),
				required("text", prose(longMax)),
				required("verify", prose(longMax)))),
			required("slices", listOfObjects("id",
				required("id", prose(shortMax)),
				required("title", prose(shortMax)),
				optional("needs", listOf(prose(shortMax))),
				required("files", listOf(node{kind: kindText, max: shortMax, hint: "。リポジトリの根からの相対。末尾が / ならその下の全部"})),
				required("criteria", listOf(prose(shortMax))))),
			optional("schema_change", flag())),
		rules: shapeDesignRules,
	}
}

func shapeDesignRules(body map[string]any, _ bool) []message.Text {
	var problems []message.Text
	criteria := idsOf(body, "criteria")
	slices := idsOf(body, "slices")
	if len(criteria) == 0 {
		problems = append(problems, message.New("design.criteria に受け入れの条件が1つ以上要る",
			"design.criteria needs at least one acceptance criterion"))
	}
	if len(slices) == 0 {
		problems = append(problems, message.New("design.slices にスライスが1つ以上要る",
			"design.slices needs at least one slice"))
	}
	for i, row := range rowsOf(body, "slices") {
		path := fmt.Sprintf("design.slices[%d]", i)
		for _, ref := range stringsOf(row["criteria"]) {
			if !criteria[ref] {
				problems = append(problems, message.New("%s.criteria の %s が design.criteria に無い",
					"%s.criteria has %s, which is not in design.criteria", path, ref))
			}
		}
		for _, ref := range stringsOf(row["needs"]) {
			if !slices[ref] || ref == row["id"] {
				problems = append(problems, message.New("%s.needs の %s が、ほかのスライスの id でない",
					"%s.needs has %s, which is not the id of another slice", path, ref))
			}
		}
	}
	return problems
}

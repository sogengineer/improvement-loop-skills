// WHY: DB の形の問いをここで求めると、承認の後に問いなしで出し直した設計まで断る
package reply

import "fmt"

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

func shapeDesignRules(body map[string]any, _ bool) []string {
	var problems []string
	criteria := idsOf(body, "criteria")
	slices := idsOf(body, "slices")
	if len(criteria) == 0 {
		problems = append(problems, "design.criteria に受け入れの条件が1つ以上要る")
	}
	if len(slices) == 0 {
		problems = append(problems, "design.slices にスライスが1つ以上要る")
	}
	for i, row := range rowsOf(body, "slices") {
		path := fmt.Sprintf("design.slices[%d]", i)
		for _, ref := range stringsOf(row["criteria"]) {
			if !criteria[ref] {
				problems = append(problems, fmt.Sprintf("%s.criteria の %s が design.criteria に無い", path, ref))
			}
		}
		for _, ref := range stringsOf(row["needs"]) {
			if !slices[ref] || ref == row["id"] {
				problems = append(problems, fmt.Sprintf("%s.needs の %s が、ほかのスライスの id でない", path, ref))
			}
		}
	}
	return problems
}

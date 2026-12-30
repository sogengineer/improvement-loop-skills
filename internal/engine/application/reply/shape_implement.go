package reply

import "github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"

const (
	shapeImplementFixed    = "fixed"
	shapeImplementRebutted = "rebutted"
)

//declscope:shared
func shapeImplement() shape {
	return shape{
		body: object(
			collected("commits", listOf(prose(shortMax))),
			collected("files", listOf(prose(shortMax))),
			collected("merged", flag()),
			collected("conflicts", listOf(prose(shortMax))),
			collected("guard_refused", listOf(prose(longMax))),
			required("handoff", object(
				required("files", listOf(prose(shortMax))),
				required("criteria_met", listOf(prose(shortMax))),
				optional("notes", loose(longMax)))),
			optional("defect", prose(longMax)),
			optional("replies", listOfObjects("finding",
				required("finding", prose(shortMax)),
				required("action", oneOf(shapeImplementFixed, shapeImplementRebutted)),
				required("evidence", loose(longMax)),
				optional("guard", object(
					required("file", prose(shortMax)),
					required("name", prose(shortMax)))),
				optional("lint", object(
					required("rule", prose(shortMax)),
					required("files", listOf(prose(shortMax)))))))),
		rules: shapeImplementRules,
	}
}

func shapeImplementRules(body map[string]any, _ bool) []message.Text {
	var problems []message.Text
	for i, row := range rowsOf(body, "replies") {
		if row["action"] == shapeImplementRebutted && !filled(row["evidence"]) {
			problems = append(problems, message.New("implement.replies[%d].evidence が要る（退けるときは証拠を書く）",
				"implement.replies[%d].evidence is required (give the evidence when you rebut a finding)", i))
		}
	}
	return problems
}

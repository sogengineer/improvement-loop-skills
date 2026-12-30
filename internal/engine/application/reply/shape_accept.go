package reply

import (
	"slices"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

//declscope:shared
func shapeAccept() shape {
	return shape{
		body: object(
			required("criteria", listOfObjects("id",
				required("id", prose(shortMax)),
				required("verdict", oneOf("met", "unmet", "unverifiable")),
				optional("evidence", node{kind: kindText, max: shortMax, hint: "。met なら、その条件の証拠のファイル1つの場所だけ（作業の場所の根からの相対か絶対）。説明・複数の場所・* は断られる"}))),
			optional("pull_body", node{kind: kindText, max: longMax, hint: "。全部の条件が met なら必須。PR の本文を書いたファイルの場所（「PR の本文を書く場所」のとおり）"}),
			collected("pull_body_text", loose(longMax))),
		rules: shapeAcceptRules,
	}
}

func shapeAcceptRules(body map[string]any, _ bool) []message.Text {
	var problems []message.Text
	rows := rowsOf(body, "criteria")
	unmet := slices.ContainsFunc(rows, func(row map[string]any) bool { return row["verdict"] != "met" })
	if len(rows) > 0 && !unmet && !filled(body["pull_body"]) {
		problems = append(problems, message.New("accept.pull_body が要る（全部の条件が met なら、PR の本文を「PR の本文を書く場所」に書き、その場所を返す）",
			"accept.pull_body is required (when every criterion is met, write the PR description at the path given in the prompt and return that path)"))
	}
	for i, row := range rows {
		if row["verdict"] == "met" && !filled(row["evidence"]) {
			problems = append(problems, message.New("accept.criteria[%d].evidence が要る（met は証拠の場所を書く）",
				"accept.criteria[%d].evidence is required (for met, write the path of the evidence)", i))
		}
	}
	return problems
}

package reply

import (
	"fmt"
	"slices"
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

func shapeAcceptRules(body map[string]any, _ bool) []string {
	var problems []string
	rows := rowsOf(body, "criteria")
	unmet := slices.ContainsFunc(rows, func(row map[string]any) bool { return row["verdict"] != "met" })
	if len(rows) > 0 && !unmet && !filled(body["pull_body"]) {
		problems = append(problems, "accept.pull_body が要る（全部の条件が met なら、PR の本文を「PR の本文を書く場所」に書き、その場所を返す）")
	}
	for i, row := range rows {
		if row["verdict"] == "met" && !filled(row["evidence"]) {
			problems = append(problems, fmt.Sprintf("accept.criteria[%d].evidence が要る（met は証拠の場所を書く）", i))
		}
	}
	return problems
}

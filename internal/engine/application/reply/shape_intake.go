package reply

import (
	"fmt"
	"regexp"
)

const (
	shapeIntakeAdopt     = "adopt"
	shapeIntakeDefer     = "defer"
	shapeIntakeAwaiting  = "awaiting_answer"
	shapeIntakeBranchMax = 50
)

var shapeIntakeBranchForm = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+){1,5}$`)

//declscope:shared
func shapeIntake() shape {
	return shape{
		body: object(required("requests", listOfObjects("id",
			required("id", prose(shortMax)),
			required("title", prose(shortMax)),
			required("source", oneOf("human", "ai", "growth")),
			required("score", number()),
			required("verdict", oneOf(shapeIntakeAdopt, shapeIntakeDefer, shapeIntakeAwaiting)),
			optional("theme", prose(shortMax)),
			optional("branch", node{kind: kindText, max: shapeIntakeBranchMax, hint: "。採る要求で必須。何をする PR かが分かる英語（例 tell-user-save-failed）"}),
			optional("why", node{kind: kindText, max: longMax, hint: "。採る要求で必須。誰が・どの場面で・何に困り、どうなればよいか。根拠の場所"}),
			optional("reconsider_when", prose(longMax)),
			optional("remediates", number())))),
		rules: shapeIntakeRules,
	}
}

func shapeIntakeRules(body map[string]any, _ bool) []string {
	var problems []string
	branches, themes := map[any]any{}, map[any]any{}
	for i, row := range rowsOf(body, "requests") {
		path := fmt.Sprintf("intake.requests[%d]", i)
		switch row["verdict"] {
		case shapeIntakeAdopt:
			if !filled(row["theme"]) {
				problems = append(problems, path+".theme が要る（採るときはテーマの名を書く）")
			}
			if !filled(row["why"]) {
				problems = append(problems, path+".why が要る（採るときは、誰が・どの場面で・何に困り、どうなればよいかと根拠の場所を書く）")
			}
			problems = append(problems, shapeIntakeBranchRules(path, row, branches, themes)...)
		case shapeIntakeDefer:
			if !filled(row["reconsider_when"]) {
				problems = append(problems, path+".reconsider_when が要る（見送りは再び扱う条件を書く）")
			}
		}
	}
	return problems
}

// WHY: テーマの名と PR のブランチ名は1対1。2つのテーマが同じ名だと1本の PR に混ざる
func shapeIntakeBranchRules(path string, row map[string]any, branches, themes map[any]any) []string {
	name, _ := row["branch"].(string)
	if !filled(name) {
		return []string{path + ".branch が要る（採るときは PR のブランチ名を英語で書く。例 tell-user-save-failed）"}
	}
	var problems []string
	if !shapeIntakeBranchForm.MatchString(name) || len(name) > shapeIntakeBranchMax {
		problems = append(problems, fmt.Sprintf("%s.branch %q は、小文字の英数の語を - で2〜6個つなぎ、全体で%d字までにする（先頭は英字。例 tell-user-save-failed）", path, name, shapeIntakeBranchMax))
	}
	theme := row["theme"]
	if other, ok := branches[theme]; ok && other != name {
		problems = append(problems, fmt.Sprintf("%s.branch は、同じテーマの要求と同じ %v にする", path, other))
	}
	if other, ok := themes[name]; ok && other != theme {
		problems = append(problems, fmt.Sprintf("%s.branch %q は別のテーマ %v が使っている。テーマごとに違う名にする", path, name, other))
	}
	branches[theme], themes[name] = name, theme
	return problems
}

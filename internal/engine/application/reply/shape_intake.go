package reply

import (
	"fmt"
	"regexp"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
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

func shapeIntakeRules(body map[string]any, _ bool) []message.Text {
	var problems []message.Text
	branches, themes := map[any]any{}, map[any]any{}
	for i, row := range rowsOf(body, "requests") {
		path := fmt.Sprintf("intake.requests[%d]", i)
		switch row["verdict"] {
		case shapeIntakeAdopt:
			if !filled(row["theme"]) {
				problems = append(problems, message.New("%s.theme が要る（採るときはテーマの名を書く）",
					"%s.theme is required (name the theme when you adopt a request)", path))
			}
			if !filled(row["why"]) {
				problems = append(problems, message.New("%s.why が要る（採るときは、誰が・どの場面で・何に困り、どうなればよいかと根拠の場所を書く）",
					"%s.why is required (when you adopt a request, write who has what trouble in which situation, what should change, and where the grounds are)", path))
			}
			problems = append(problems, shapeIntakeBranchRules(path, row, branches, themes)...)
		case shapeIntakeDefer:
			if !filled(row["reconsider_when"]) {
				problems = append(problems, message.New("%s.reconsider_when が要る（見送りは再び扱う条件を書く）",
					"%s.reconsider_when is required (when you defer a request, write the condition to reconsider it)", path))
			}
		}
	}
	return problems
}

// WHY: テーマの名と PR のブランチ名は1対1。2つのテーマが同じ名だと1本の PR に混ざる
func shapeIntakeBranchRules(path string, row map[string]any, branches, themes map[any]any) []message.Text {
	name, _ := row["branch"].(string)
	if !filled(name) {
		return []message.Text{message.New("%s.branch が要る（採るときは PR のブランチ名を英語で書く。例 tell-user-save-failed）",
			"%s.branch is required (when you adopt a request, write the branch name of the PR in English, for example tell-user-save-failed)", path)}
	}
	var problems []message.Text
	if !shapeIntakeBranchForm.MatchString(name) || len(name) > shapeIntakeBranchMax {
		problems = append(problems, message.New("%s.branch %q は、小文字の英数の語を - で2〜6個つなぎ、全体で%d字までにする（先頭は英字。例 tell-user-save-failed）",
			"%s.branch %q must be 2 to 6 words of lowercase letters and digits joined with -, up to %d characters in all (starting with a letter, for example tell-user-save-failed)", path, name, shapeIntakeBranchMax))
	}
	theme := row["theme"]
	if other, ok := branches[theme]; ok && other != name {
		problems = append(problems, message.New("%s.branch は、同じテーマの要求と同じ %v にする",
			"%s.branch must be %v, the same as the other requests of the theme", path, other))
	}
	if other, ok := themes[name]; ok && other != theme {
		problems = append(problems, message.New("%s.branch %q は別のテーマ %v が使っている。テーマごとに違う名にする",
			"%s.branch %q is used by another theme, %v. Give each theme its own name", path, name, other))
	}
	branches[theme], themes[name] = name, theme
	return problems
}

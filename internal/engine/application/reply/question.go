package reply

import (
	"fmt"
	"regexp"
)

const (
	questionTitleMax          = 80
	questionPremise           = 200
	questionChoiceLabelMax    = 40
	questionChoiceEffectMax   = 100
	questionWhyMax            = 120
	questionChoiceCountMin    = 2
	questionChoiceCountMax    = 5
	questionKindDecision      = "decision"
	questionKindRepair        = "repair"
	questionRethinkChoiceName = "作りを見直す"
)

var questionChoiceIDPattern = regexp.MustCompile(`\A[a-z0-9]+(?:-[a-z0-9]+)*\z`)

//declscope:shared
func questionsNode() node {
	return listOfObjects("id",
		required("id", prose(shortMax)),
		required("kind", oneOf(questionKindDecision, questionKindRepair)),
		required("title", prose(questionTitleMax)),
		required("premise", prose(questionPremise)),
		required("choices", listOfObjects("id",
			required("id", prose(shortMax)),
			required("label", prose(questionChoiceLabelMax)),
			required("effect", prose(questionChoiceEffectMax)))),
		required("recommended", prose(shortMax)),
		required("why", prose(questionWhyMax)))
}

// WHY: 問いは1回に1つ。答え1つでレーンが動くので、2つ目からは答えられずに消える
//
//declscope:shared
func questionRules(rows []map[string]any) []string {
	problems := make([]string, 0, len(rows))
	if len(rows) > 1 {
		problems = append(problems, fmt.Sprintf("questions は1回に1つにする（%d 件）。答え1つでレーンが動き出すので、2つ目からは答えられずに消える。次の問いは答えを受けた後に出す", len(rows)))
	}
	for i, row := range rows {
		path := fmt.Sprintf("questions[%d]", i)
		for _, key := range []string{"title", "premise", "why"} {
			problems = append(problems, plainProblems(path+"."+key, row[key].(string))...)
		}
		problems = append(problems, questionChoiceRules(path, row)...)
	}
	return problems
}

func questionChoiceRules(path string, row map[string]any) []string {
	var problems []string
	choices := rowsOf(row, "choices")
	if len(choices) < questionChoiceCountMin || len(choices) > questionChoiceCountMax {
		problems = append(problems, fmt.Sprintf("%s.choices は %d〜%d 件にする（%d 件）", path, questionChoiceCountMin, questionChoiceCountMax, len(choices)))
	}
	recommended, rethink := false, false
	for j, choice := range choices {
		at := fmt.Sprintf("%s.choices[%d]", path, j)
		id := choice["id"].(string)
		if !questionChoiceIDPattern.MatchString(id) {
			problems = append(problems, at+".id は英小文字・数字・ハイフンだけにする")
		}
		recommended = recommended || id == row["recommended"]
		rethink = rethink || choice["label"] == questionRethinkChoiceName
		for _, key := range []string{"label", "effect"} {
			problems = append(problems, plainProblems(at+"."+key, choice[key].(string))...)
		}
	}
	if !recommended {
		problems = append(problems, path+".recommended が choices のどれの id でもない")
	}
	if row["kind"] == questionKindRepair && !rethink {
		problems = append(problems, path+" は repair なので、label が「"+questionRethinkChoiceName+"」の選択肢が要る")
	}
	return problems
}

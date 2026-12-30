package reply

import (
	"fmt"
	"regexp"
	"slices"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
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
	questionRethinkEnglish    = "Rework the design"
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

// WHY: 依頼文が求める選択肢の字と検査が求める字がずれると、直しの問いが何度出しても断られる
func QuestionRethinkChoice(l message.Language) string {
	if l == message.English {
		return questionRethinkEnglish
	}
	return questionRethinkChoiceName
}

// WHY: 英語は同じ中身が長くなるので、日本語の目安のままだと問いが言葉足らずになる
//
//declscope:shared
func questionStretched(n node) node {
	if n.item != nil {
		element := questionStretched(*n.item)
		n.item = &element
	}
	n.fields = slices.Clone(n.fields)
	for i, f := range n.fields {
		switch f.key {
		case "title", "premise", "label", "effect", "why":
			n.fields[i].shape.max *= 2
		default:
			n.fields[i].shape = questionStretched(f.shape)
		}
	}
	return n
}

// WHY: 問いは1回に1つ。答え1つでレーンが動くので、2つ目からは答えられずに消える
//
//declscope:shared
func questionRules(rows []map[string]any) []message.Text {
	return questionRulesIn(rows, message.Japanese, plainProblems)
}

//declscope:shared
func questionEnglishRules(rows []map[string]any) []message.Text {
	return questionRulesIn(rows, message.English, plainEnglishProblems)
}

func questionRulesIn(rows []map[string]any, l message.Language, plain func(string, string) []message.Text) []message.Text {
	problems := make([]message.Text, 0, len(rows))
	if len(rows) > 1 {
		problems = append(problems, message.New("questions は1回に1つにする（%d 件）。答え1つでレーンが動き出すので、2つ目からは答えられずに消える。次の問いは答えを受けた後に出す",
			"Ask one question at a time in questions (there are %d). One answer sets the lane moving, so the others disappear unanswered. Ask the next one after you get the answer", len(rows)))
	}
	for i, row := range rows {
		path := fmt.Sprintf("questions[%d]", i)
		for _, key := range []string{"title", "premise", "why"} {
			problems = append(problems, plain(path+"."+key, row[key].(string))...)
		}
		problems = append(problems, questionChoiceRules(path, row, QuestionRethinkChoice(l), plain)...)
	}
	return problems
}

func questionChoiceRules(path string, row map[string]any, rethinkName string, plain func(string, string) []message.Text) []message.Text {
	var problems []message.Text
	choices := rowsOf(row, "choices")
	if len(choices) < questionChoiceCountMin || len(choices) > questionChoiceCountMax {
		problems = append(problems, message.New("%s.choices は %d〜%d 件にする（%d 件）", "%s.choices must have %d to %d items (it has %d)", path, questionChoiceCountMin, questionChoiceCountMax, len(choices)))
	}
	recommended, rethink := false, false
	for j, choice := range choices {
		at := fmt.Sprintf("%s.choices[%d]", path, j)
		id := choice["id"].(string)
		if !questionChoiceIDPattern.MatchString(id) {
			problems = append(problems, message.New("%s.id は英小文字・数字・ハイフンだけにする", "%s.id may use only lowercase letters, digits and hyphens", at))
		}
		recommended = recommended || id == row["recommended"]
		rethink = rethink || choice["label"] == rethinkName
		for _, key := range []string{"label", "effect"} {
			problems = append(problems, plain(at+"."+key, choice[key].(string))...)
		}
	}
	if !recommended {
		problems = append(problems, message.New("%s.recommended が choices のどれの id でもない", "%s.recommended is not the id of any of the choices", path))
	}
	if row["kind"] == questionKindRepair && !rethink {
		problems = append(problems, message.New("%s は repair なので、label が「%s」の選択肢が要る", "%s is a repair, so it needs a choice labeled \"%s\"", path, rethinkName))
	}
	return problems
}

package reply

import (
	"encoding/json"
	"fmt"
	"sort"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

const checkQuestionsKey = "questions"

// WHY: エンジンが集める欄も返答の値のまま返る。包みが上書きしないと、エージェントの申告が事実になる
func Check(id domain.StepID, reply string) (*result.Step, []string) {
	return checkWith(id, reply, questionRules)
}

// WHY: 日本語の問いの決まりのままだと、普通の英語で書いた問いが断られて人に届かない
func CheckEnglish(id domain.StepID, reply string) (*result.Step, []string) {
	return checkWith(id, reply, questionEnglishRules)
}

func checkWith(id domain.StepID, reply string, rules func([]map[string]any) []string) (*result.Step, []string) {
	known, ok := shapeOf(id)
	if !ok {
		return nil, []string{fmt.Sprintf("ステップ %s は契約に無い", id)}
	}
	top, err := extractReply(reply)
	if err != nil {
		return nil, []string{err.Error()}
	}
	problems := checkTopProblems(id, top)
	asking := false
	if value := top[checkQuestionsKey]; value != nil {
		problems = append(problems, checkQuestionProblems(value, rules)...)
		list, isList := value.([]any)
		asking = isList && len(list) > 0
	}
	if body, present := top[string(id)]; present {
		problems = append(problems, checkBodyProblems(id, known, body, asking)...)
	} else if !asking {
		problems = append(problems, fmt.Sprintf("返答に %s の欄が無い（人に問うときは questions だけでもよい）", id))
	}
	if len(problems) > 0 {
		return nil, problems
	}
	return checkDecodeStep(top)
}

// WHY: 設計書と PR の本文の場所は実行ごとに違い返答の形の表に書けないので、包みの組み立てで Check に重ねる
func CheckAt(document, pullBody string, language message.Language) func(domain.StepID, string) (*result.Step, []string) {
	check := Check
	if language == message.English {
		check = CheckEnglish
	}
	return func(id domain.StepID, reply string) (*result.Step, []string) {
		step, problems := check(id, reply)
		if step != nil && step.Design != nil && step.Design.Document != document {
			return nil, []string{fmt.Sprintf("design.document は %s にする（設計書もこの場所に書く。返答は %s）", document, step.Design.Document)}
		}
		if step != nil && step.Accept != nil && step.Accept.PullBody != "" && step.Accept.PullBody != pullBody {
			return nil, []string{fmt.Sprintf("accept.pull_body は %s にする（本文もこの場所に書く。返答は %s）", pullBody, step.Accept.PullBody)}
		}
		return step, problems
	}
}

func checkTopProblems(id domain.StepID, top map[string]any) []string {
	var unknown []string
	for key := range top {
		if key != string(id) && key != checkQuestionsKey {
			unknown = append(unknown, key)
		}
	}
	if len(unknown) == 0 {
		return nil
	}
	sort.Strings(unknown)
	return []string{fmt.Sprintf("返答に契約に無いキー %v がある（%s の返答は %s と %s だけ）", unknown, id, id, checkQuestionsKey)}
}

func checkQuestionProblems(value any, rules func([]map[string]any) []string) []string {
	var problems []string
	questionsNode().check(value, checkQuestionsKey, &problems)
	if len(problems) > 0 {
		return problems
	}
	rows, _ := value.([]any)
	typed := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		typed = append(typed, row.(map[string]any))
	}
	return rules(typed)
}

func checkBodyProblems(id domain.StepID, known shape, body any, asking bool) []string {
	var problems []string
	known.body.check(body, string(id), &problems)
	if len(problems) > 0 || known.rules == nil {
		return problems
	}
	return known.rules(body.(map[string]any), asking)
}

func checkDecodeStep(top map[string]any) (*result.Step, []string) {
	raw, err := json.Marshal(top)
	if err != nil {
		return nil, []string{fmt.Sprintf("返答を組み直せない: %v", err)}
	}
	var step result.Step
	if err := json.Unmarshal(raw, &step); err != nil {
		return nil, []string{fmt.Sprintf("返答を結果の形へ写せない: %v", err)}
	}
	return &step, nil
}

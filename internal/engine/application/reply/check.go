package reply

import (
	"encoding/json"
	"sort"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

const checkQuestionsKey = "questions"

// WHY: エンジンが集める欄も返答の値のまま返る。包みが上書きしないと、エージェントの申告が事実になる
func Check(id domain.StepID, reply string) (*result.Step, []string) {
	return checkWith(id, reply, message.Japanese, questionRules, shapeFormalOff, false)
}

// WHY: 日本語の問いの決まりのままだと、普通の英語で書いた問いが断られて人に届かない
func CheckEnglish(id domain.StepID, reply string) (*result.Step, []string) {
	return checkWith(id, reply, message.English, questionEnglishRules, shapeFormalOff, false)
}

func checkWith(id domain.StepID, reply string, l message.Language, rules func([]map[string]any) []message.Text, formal shapeFormalMode, growth bool) (*result.Step, []string) {
	step, problems := checkReply(id, reply, rules, formal, growth)
	if len(problems) == 0 && formal == shapeFormalAsked {
		problems = shapeFormalOrderProblems(step, l)
	}
	if len(problems) == 0 {
		return step, nil
	}
	said := make([]string, 0, len(problems))
	for _, p := range problems {
		said = append(said, p.In(l))
	}
	return step, said
}

func checkReply(id domain.StepID, reply string, rules func([]map[string]any) []message.Text, formal shapeFormalMode, growth bool) (*result.Step, []message.Text) {
	known, ok := shapeFormalOf(id, formal)
	if !ok {
		return nil, []message.Text{message.New("ステップ %s は契約に無い", "Step %s is not in the contract", id)}
	}
	known = shapeGrowthOf(known, id, growth)
	top, err := extractReply(reply)
	if err != nil {
		return nil, []message.Text{message.FromError(err)}
	}
	shapeFormalForget(id, top, formal)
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
		problems = append(problems, message.New("返答に %s の欄が無い（人に問うときは questions だけでもよい）",
			"The reply has no %s field (when asking a person, questions alone is enough)", id))
	}
	if len(problems) == 0 && formal == shapeFormalAsked && id == domain.StepDesign && asking {
		problems = shapeFormalAskProblems(top, rowsOf(top, checkQuestionsKey))
	}
	if len(problems) > 0 {
		return nil, problems
	}
	return checkDecodeStep(top)
}

// WHY: 設計書と PR の本文の場所は実行ごとに違い返答の形の表に書けないので、包みの組み立てで Check に重ねる
func CheckAt(document, pullBody string, language message.Language, opts ...ShapeGrowthOption) func(domain.StepID, string) (*result.Step, []string) {
	return checkAt(document, pullBody, language, shapeFormalOff, opts)
}

// WHY: formal_check を求める返答の形は、off のループの形と分けないと、欄の無い返答が断られる
func CheckFormalAt(document, pullBody string, language message.Language, opts ...ShapeGrowthOption) func(domain.StepID, string) (*result.Step, []string) {
	return checkAt(document, pullBody, language, shapeFormalAsked, opts)
}

// WHY: エンジンが飛ばすと決めた試行で、前の返答を写した formal_check を断ると、余分に差し戻す
func CheckFormalSkippedAt(document, pullBody string, language message.Language, opts ...ShapeGrowthOption) func(domain.StepID, string) (*result.Step, []string) {
	return checkAt(document, pullBody, language, shapeFormalDropped, opts)
}

func checkAt(document, pullBody string, language message.Language, formal shapeFormalMode, opts []ShapeGrowthOption) func(domain.StepID, string) (*result.Step, []string) {
	check, rules := Check, questionRules
	if language == message.English {
		check, rules = CheckEnglish, questionEnglishRules
	}
	if growth := shapeGrowthWanted(opts); formal != shapeFormalOff || growth {
		check = func(id domain.StepID, reply string) (*result.Step, []string) {
			return checkWith(id, reply, language, rules, formal, growth)
		}
	}
	return func(id domain.StepID, reply string) (*result.Step, []string) {
		step, problems := check(id, reply)
		if step != nil && step.Design != nil && step.Design.Document != document {
			return nil, []string{message.New("design.document は %s にする（設計書もこの場所に書く。返答は %s）",
				"Set design.document to %s (write the design document there too; the reply has %s)", document, step.Design.Document).In(language)}
		}
		if step != nil && step.Accept != nil && step.Accept.PullBody != "" && step.Accept.PullBody != pullBody {
			return nil, []string{message.New("accept.pull_body は %s にする（本文もこの場所に書く。返答は %s）",
				"Set accept.pull_body to %s (write the PR description there too; the reply has %s)", pullBody, step.Accept.PullBody).In(language)}
		}
		return step, problems
	}
}

func checkTopProblems(id domain.StepID, top map[string]any) []message.Text {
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
	return []message.Text{message.New("返答に契約に無いキー %v がある（%s の返答は %s と %s だけ）",
		"The reply has keys that are not in the contract: %v (a reply for %s has only %s and %s)", unknown, id, id, checkQuestionsKey)}
}

func checkQuestionProblems(value any, rules func([]map[string]any) []message.Text) []message.Text {
	var problems []message.Text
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

func checkBodyProblems(id domain.StepID, known shape, body any, asking bool) []message.Text {
	var problems []message.Text
	known.body.check(body, string(id), &problems)
	if len(problems) > 0 || known.rules == nil {
		return problems
	}
	return known.rules(body.(map[string]any), asking)
}

func checkDecodeStep(top map[string]any) (*result.Step, []message.Text) {
	raw, err := json.Marshal(top)
	if err != nil {
		return nil, []message.Text{message.New("返答を組み直せない: %v", "Cannot rebuild the reply: %v", err)}
	}
	var step result.Step
	if err := json.Unmarshal(raw, &step); err != nil {
		return nil, []message.Text{message.New("返答を結果の形へ写せない: %v", "Cannot map the reply to the shape of a result: %v", err)}
	}
	return &step, nil
}

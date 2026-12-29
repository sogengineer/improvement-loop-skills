//declscope:core

package brief

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/reply"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/step"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

const (
	pullBodyTemplate = "pull_body"
	commonTemplate   = "common"
	taskStep         = domain.StepImplement
)

// WHY: 雛形のフォルダ text/ は数の上限があるので、英語の見本は別のフォルダの名で引く
const EnglishPullBodyTemplate = "english/pull_body"

type TemplateSource interface {
	Text(name string) (string, error)
}

type Inputs struct {
	Templates TemplateSource
	Round     int
	Theme     string
	Slice     string
	Attempt   int
	Task      string
	Documents string
	Decisions string
	Answers   []result.Answer
	Handoff   string
	Redo      []string
	Refused   string
	ReplyPath string
	Quota     int
	Language  message.Language
}

func Render(id domain.StepID, in Inputs) (string, error) {
	name, ok := templateOf(id)
	if !ok {
		return "", fmt.Errorf("ステップ %s は表に無い", id)
	}
	if name == "" {
		return "", fmt.Errorf("ステップ %s はエンジンが行うので、依頼文を作らない", id)
	}
	if err := checkInputs(id, in); err != nil {
		return "", err
	}
	sketch, known := reply.SketchIn(id, in.Language)
	if !known {
		return "", fmt.Errorf("ステップ %s の返答の形が無い", id)
	}
	values := map[string]string{
		"step": string(id), "round": strconv.Itoa(in.Round), "theme": in.Theme, "slice": in.Slice,
		"attempt": strconv.Itoa(in.Attempt), "task": in.Task, "inputs": in.Documents, "decisions": in.Decisions,
		"answers": answerLines(in.Answers), "handoff": in.Handoff, "redo": bulletLines(in.Redo), "refused": in.Refused,
		"reply_shape": sketch, "reply_path": in.ReplyPath, "quota": "",
		"language": writingLanguage(in.Language), "rethink_choice": reply.QuestionRethinkChoice(in.Language),
	}
	if id == domain.StepAccept {
		body := pullBodyWriting(in.Language)
		sample, err := in.Templates.Text(body.template)
		if err != nil {
			return "", fmt.Errorf("雛形 %s を読めない: %w", body.template, err)
		}
		values["pull_body"] = strings.TrimRight(sample, "\n")
		values["body_style"], values["body_runes"] = body.style, body.runes
	}
	if in.Quota > 0 {
		values["quota"] = strconv.Itoa(in.Quota)
	}
	parts := make([]string, 0, 2)
	for _, name := range []string{commonTemplate, name} {
		text, err := in.Templates.Text(name)
		if err != nil {
			return "", fmt.Errorf("雛形 %s を読めない: %w", name, err)
		}
		filled, err := layoutFillSlots(text, values)
		if err != nil {
			return "", fmt.Errorf("雛形 %s: %w", name, err)
		}
		parts = append(parts, strings.TrimRight(filled, "\n"))
	}
	return strings.Join(parts, "\n\n") + "\n", nil
}

// WHY: 依頼文の指示は日本語のままなので、message の組でなく、書かせる言語の名だけを選ぶ
func writingLanguage(l message.Language) string {
	if l == message.English {
		return "英語"
	}
	return "日本語"
}

type bodyWriting struct{ template, style, runes string }

func pullBodyWriting(l message.Language) bodyWriting {
	if l == message.English {
		return bodyWriting{EnglishPullBodyTemplate, "平易な英語の短い文", "4,000"}
	}
	return bodyWriting{pullBodyTemplate, "です・ます調の短い文", "2,000"}
}

func templateOf(id domain.StepID) (string, bool) {
	for _, row := range step.Table() {
		if row.ID() == id {
			return row.Template(), true
		}
	}
	return "", false
}

func checkInputs(id domain.StepID, in Inputs) error {
	switch {
	case in.Templates == nil:
		return errors.New("雛形の置き場（Templates）が無い")
	case in.Round < 1 || in.Attempt < 1:
		return fmt.Errorf("周 %d・試行 %d は1以上にする", in.Round, in.Attempt)
	case in.ReplyPath == "":
		return errors.New("返答の置き場（ReplyPath）が無い")
	case id == taskStep && strings.TrimSpace(in.Task) == "":
		return errors.New("implement は今回の仕事（Task）が要る")
	case id != taskStep && in.Task != "":
		return fmt.Errorf("今回の仕事（Task）を差し替えてよいのは %s だけ", taskStep)
	}
	return nil
}

func answerLines(answers []result.Answer) string {
	lines := make([]string, 0, len(answers))
	for _, answer := range answers {
		line := "- " + answer.Question + ": " + answer.Choice
		if answer.Text != "" {
			line += "（" + answer.Text + "）"
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

func bulletLines(reasons []string) string {
	lines := make([]string, 0, len(reasons))
	for _, reason := range reasons {
		lines = append(lines, "- "+reason)
	}
	return strings.Join(lines, "\n")
}

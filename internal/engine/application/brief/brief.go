//declscope:core

package brief

import (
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

const PrinciplesTemplate = "principles"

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
	FormalDir string
	Rules     string
	Room      string
}

func Render(id domain.StepID, in Inputs) (string, error) {
	name, ok := templateOf(id)
	if !ok {
		return "", message.Errorf("ステップ %s は表に無い", "Step %s is not in the table", id)
	}
	if name == "" {
		return "", message.Errorf("ステップ %s はエンジンが行うので、依頼文を作らない", "Step %s is done by the engine, so it has no prompt", id)
	}
	if err := checkInputs(id, in); err != nil {
		return "", err
	}
	sketchOf := reply.SketchIn
	if id == domain.StepDesign && in.FormalDir != "" {
		sketchOf = reply.SketchFormalIn
	}
	var opts []reply.ShapeGrowthOption
	if id == domain.StepDesign && in.Room != "" {
		opts = append(opts, reply.ShapeGrowthAsked)
	}
	sketch, known := sketchOf(id, in.Language, opts...)
	if !known {
		return "", message.Errorf("ステップ %s の返答の形が無い", "Step %s has no reply shape", id)
	}
	principles, err := in.Templates.Text(PrinciplesTemplate)
	if err != nil {
		return "", message.Errorf("雛形 %s を読めない: %w", "Cannot read the template %s: %w", PrinciplesTemplate, err)
	}
	values := map[string]string{
		"principles": strings.TrimRight(principles, "\n"),
		"step":       string(id), "round": strconv.Itoa(in.Round), "theme": in.Theme, "slice": in.Slice,
		"attempt": strconv.Itoa(in.Attempt), "task": in.Task, "inputs": in.Documents, "decisions": in.Decisions,
		"answers": answerLines(in.Answers), "handoff": in.Handoff, "redo": bulletLines(in.Redo), "refused": in.Refused,
		"reply_shape": sketch, "reply_path": in.ReplyPath, "quota": "",
		"language": writingLanguage(in.Language), "rethink_choice": reply.QuestionRethinkChoice(in.Language),
		"formal_dir": in.FormalDir, "rules": in.Rules, "room": in.Room,
	}
	if id == domain.StepAccept {
		body := pullBodyWriting(in.Language)
		sample, err := in.Templates.Text(body.template)
		if err != nil {
			return "", message.Errorf("雛形 %s を読めない: %w", "Cannot read the template %s: %w", body.template, err)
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
			return "", message.Errorf("雛形 %s を読めない: %w", "Cannot read the template %s: %w", name, err)
		}
		filled, err := layoutFillSlots(text, values)
		if err != nil {
			return "", message.Errorf("雛形 %s: %w", "Template %s: %w", name, err)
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
		return message.Errorf("雛形の置き場（Templates）が無い", "There is no source of templates (Templates)")
	case in.Round < 1 || in.Attempt < 1:
		return message.Errorf("周 %d・試行 %d は1以上にする", "Round %d and attempt %d must be 1 or more", in.Round, in.Attempt)
	case in.ReplyPath == "":
		return message.Errorf("返答の置き場（ReplyPath）が無い", "There is no place for the reply (ReplyPath)")
	case id == taskStep && strings.TrimSpace(in.Task) == "":
		return message.Errorf("implement は今回の仕事（Task）が要る", "implement needs the work to do (Task)")
	case id != taskStep && in.Task != "":
		return message.Errorf("今回の仕事（Task）を差し替えてよいのは %s だけ", "Only %s may replace the work to do (Task)", taskStep)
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

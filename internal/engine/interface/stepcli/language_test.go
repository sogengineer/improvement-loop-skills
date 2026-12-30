//declscope:core

package stepcli

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/orderfile"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/settings"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func TestTheLanguageOfTheLoopReachesTheBriefAndTheReplyCheck(t *testing.T) {
	question := "```loop-result\n" + `{"questions":[{"id":"q1","kind":"decision","title":"Ship v2 now?","premise":"It is ready.","choices":[{"id":"ship","label":"Ship it","effect":"Users get it."},{"id":"wait","label":"Wait","effect":"Nothing changes."}],"recommended":"ship","why":"It is done."}]}` + "\n```"
	for line, written := range map[string]string{"language: en\n": "英語で書く。", "language: ja\n": "日本語で書く。", "": "日本語で書く。"} {
		loop, project := t.TempDir(), t.TempDir()
		text := "reports-dir: /r\nproject-dir: " + project + "\ncheck-command: 'true'\n" + line
		if err := os.WriteFile(settings.Pinned(loop), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		d, err := productionDeps(shape.Order{Loop: loop, Project: project})
		if err != nil {
			t.Fatal(err)
		}
		brief, err := d.RenderBrief(domain.StepIntake, wrap.BriefInputs{Order: shape.Order{Round: 1, Lane: "r1", Step: domain.StepIntake, Attempt: 1}})
		if err != nil || !strings.Contains(brief, "返す。"+written) {
			t.Errorf("%q の依頼文: %v\n%s", line, err, brief)
		}
		if _, problems := d.CheckReply(domain.StepDesign, question); (len(problems) == 0) != (line == "language: en\n") {
			t.Errorf("%q の問いの検査: %v", line, problems)
		}
	}
}

func TestTheLanguageOfTheLoopReachesThePullBodyCheckAndTheLeftFindingsHeading(t *testing.T) {
	review, err := json.Marshal(&result.Step{Review: &result.Review{Findings: []result.Finding{{ID: "f1", Severity: "low", Location: "a.go:1", Text: "a long name"}}}})
	if err != nil {
		t.Fatal(err)
	}
	found, err := domain.NewJudgedEntry(domain.NewStamp(1, 1, "r1/t", 1), domain.NewRun(domain.StepReview, domain.NewTarget("t", ""), 1), domain.GatePass, false, string(review))
	if err != nil {
		t.Fatal(err)
	}
	for line, want := range map[string]string{"language: en\n": "本文の「Findings left open」に", "language: ja\n": "本文の「残した指摘」に", "": "本文の「残した指摘」に"} {
		loop, project := t.TempDir(), t.TempDir()
		text := "reports-dir: /r\nproject-dir: " + project + "\ncheck-command: 'true'\n" + line
		if err := os.WriteFile(settings.Pinned(loop), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		d, err := productionDeps(shape.Order{Loop: loop, Project: project})
		if err != nil {
			t.Fatal(err)
		}
		if (d.Language == message.English) != (line == "language: en\n") {
			t.Errorf("%q の本文の検査に渡る言語: %q", line, d.Language)
		}
		brief, err := d.RenderBrief(domain.StepAccept, wrap.BriefInputs{Order: shape.Order{Round: 1, Lane: "r1/t", Theme: "t", Step: domain.StepAccept, Attempt: 1}, Entries: []domain.Entry{found}})
		if err != nil || !strings.Contains(brief, want) {
			t.Errorf("%q の受け入れの依頼文に %q が無い: %v\n%s", line, want, err, brief)
		}
	}
}

func TestTheFiguresOfTheRoundAreWrittenInTheLanguageOfTheLoop(t *testing.T) {
	for line, want := range map[string]string{"language: en\n": "## Figures for round 1", "language: ja\n": "## 周 1 の数字", "": "## 周 1 の数字"} {
		loop, project := t.TempDir(), t.TempDir()
		text := "reports-dir: /r\nproject-dir: " + project + "\ncheck-command: 'true'\n" + line
		if err := os.WriteFile(settings.Pinned(loop), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		d, err := productionDeps(shape.Order{Loop: loop, Project: project})
		if err != nil {
			t.Fatal(err)
		}
		file, err := d.Figures(1, nil)
		if err != nil {
			t.Fatal(err)
		}
		written, err := os.ReadFile(file)
		if err != nil || !strings.Contains(string(written), want) {
			t.Errorf("%q の数字の表に %q が無い: %v\n%s", line, want, err, written)
		}
		brief, err := d.RenderBrief(domain.StepRetro, wrap.BriefInputs{Order: shape.Order{Round: 1, Lane: "r1", Step: domain.StepRetro, Attempt: 1}})
		if err != nil || !strings.Contains(brief, want) {
			t.Errorf("%q の振り返りの依頼文に %q が無い: %v\n%s", line, want, err, brief)
		}
	}
}

func TestTheErrorsBeforeTheSettingsAreReadSpeakTheLanguageOfTheMachine(t *testing.T) {
	japanese := regexp.MustCompile(`[\p{Hiragana}\p{Katakana}\p{Han}]`)
	broken := message.Errorf("壊れた", "Broken")
	dir := t.TempDir()
	valid, other, unreadable := filepath.Join(dir, "valid.json"), filepath.Join(dir, "other.json"), filepath.Join(dir, "none.json")
	if err := orderfile.NewWriter().Write(valid, shape.Order{Lane: "r1", Step: "none"}, 1); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(other, []byte(`{"format":999}`), 0o600); err != nil {
		t.Fatal(err)
	}
	free := func() (func(), error) { return func() {}, nil }
	for name, c := range map[string]struct {
		args []string
		wait func() (func(), error)
		code int
	}{
		"使い方":         {nil, free, exitUsage},
		"空きを待てない":     {[]string{orderFlag, valid}, func() (func(), error) { return nil, broken }, exitOK},
		"入力の形の版が違う":   {[]string{orderFlag, other}, free, exitOK},
		"入力を読めない":     {[]string{orderFlag, unreadable}, free, exitError},
		"設定を組み立てられない": {[]string{orderFlag, valid}, free, exitError},
	} {
		for locale, inJapanese := range map[string]bool{"ja_JP.UTF-8": true, "en_US.UTF-8": false} {
			t.Setenv("LC_ALL", locale)
			var said strings.Builder
			code := run(c.args, &said, &said, func(shape.Order) (wrap.Deps, error) { return wrap.Deps{}, broken }, c.wait)
			if code != c.code || said.Len() == 0 || japanese.MatchString(said.String()) != inJapanese {
				t.Errorf("%s %s: %d %q", name, locale, code, said.String())
			}
		}
	}
}

func TestTheLanguageOfTheLoopReachesThePublishScriptAndTheErrorsOfTheStep(t *testing.T) {
	japanese := regexp.MustCompile(`[\p{Hiragana}\p{Katakana}\p{Han}]`)
	for _, l := range []message.Language{message.Japanese, message.English} {
		env := publishEnv([]string{"PUBLISH_LANGUAGE=x"}, settings.Settings{Language: l})
		if !slices.Equal(env, []string{"PUBLISH_LANGUAGE=x", "PUBLISH_LANGUAGE=" + string(l)}) {
			t.Errorf("公開のスクリプトに渡る環境: %q", env)
		}
		order := filepath.Join(t.TempDir(), "order.json")
		if err := orderfile.NewWriter().Write(order, shape.Order{Lane: "r1", Step: "none"}, 1); err != nil {
			t.Fatal(err)
		}
		var said strings.Builder
		build := func(shape.Order) (wrap.Deps, error) { return wrap.Deps{Language: l}, nil }
		code := run([]string{orderFlag, order}, io.Discard, &said, build, func() (func(), error) { return func() {}, nil })
		text := strings.TrimPrefix(said.String(), "loopctl step: ")
		if code != exitError || japanese.MatchString(text) != (l == message.Japanese) {
			t.Errorf("%s の誤り: %d %q", l, code, text)
		}
	}
}

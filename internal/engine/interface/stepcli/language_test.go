//declscope:core

package stepcli

import (
	"os"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/settings"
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

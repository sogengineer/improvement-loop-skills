//declscope:core

package stepcli

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/check"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/settings"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func TestProductionDepsRunTheRulesCommandOnlyWhenItIsSet(t *testing.T) {
	for _, command := range []string{"", "exit 1"} {
		loop, project := t.TempDir(), t.TempDir()
		text := "reports-dir: /r\nproject-dir: " + project + "\nimplement-check-command: '" + command + "'\n"
		if err := os.WriteFile(settings.Pinned(loop), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		d, err := productionDeps(shape.Order{Loop: loop, Project: project, Cwd: project, ResultPath: wrap.StepFile(loop, "r1/t", 1, wrap.ResultSuffix)})
		if err != nil {
			t.Fatal(err)
		}
		brief, err := d.RenderBrief(domain.StepImplement, wrap.BriefInputs{Order: shape.Order{Round: 1, Theme: "t", Slice: "a", Lane: "r1/t/a", Step: domain.StepImplement, Attempt: 1}})
		if err != nil || strings.Contains(brief, "次のコマンドも") != (command != "") {
			t.Fatalf("%q: %v\n%s", command, err, brief)
		}
		if command == "" {
			if d.Rules != "" {
				t.Errorf("設定が無いのに確かめる: %q", d.Rules)
			}
			continue
		}
		passed, _, err := d.Checks.Run(context.Background(), project, d.Rules)
		if d.Rules != check.WholeName || passed || d.Defects == nil || d.Defects(nil, 1, "t") != 0 {
			t.Errorf("確かめの組み方: %q %v %v", d.Rules, passed, err)
		}
	}
}

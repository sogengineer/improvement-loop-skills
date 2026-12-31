//declscope:core

package stepcli

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/settings"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func TestProductionDepsMeasureTheRoomOnlyWhenTheBudgetCommandIsSet(t *testing.T) {
	const reply = "```loop-result\n{\"design\":{\"growth\":[]}}\n```"
	for _, command := range []string{"", `echo '[{"id":"a","label":"b","value":1,"limit":2}]'`} {
		loop, project := t.TempDir(), t.TempDir()
		text := "reports-dir: /r\nproject-dir: " + project + "\nbudget-command: |\n  " + command + "\n"
		if err := os.WriteFile(settings.Pinned(loop), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		d, err := productionDeps(shape.Order{Loop: loop, Project: project, Cwd: project, ResultPath: wrap.StepFile(loop, "r1/t", 1, wrap.ResultSuffix)})
		if err != nil {
			t.Fatal(err)
		}
		_, problems := d.CheckReply(domain.StepDesign, reply)
		unknown := strings.Contains(strings.Join(problems, " "), "growth がある")
		if unknown != (command == "") || (d.Room != nil) != (command != "") {
			t.Fatalf("%q: %v", command, problems)
		}
		if command != "" {
			if limits, err := d.Room.Measure(context.Background(), project); err != nil || len(limits) != 1 {
				t.Fatalf("%v %v", limits, err)
			}
		}
	}
}

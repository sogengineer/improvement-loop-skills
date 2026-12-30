//declscope:core

package stepcli

import (
	"context"
	"os"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/settings"
)

func TestOnlyALoopWithTheSettingCarriesTheFormalCheck(t *testing.T) {
	for written, on := range map[string]bool{"": false, "  formal-check: off\n": false, "  formal-check: auto\n": true} {
		loop, project := t.TempDir(), t.TempDir()
		text := "reports-dir: /r\nproject-dir: " + project + "\nharness:\n  runner:\n    command: not-claude\n" + written
		if err := os.WriteFile(settings.Pinned(loop), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Setenv("TMPDIR", t.TempDir())
		d, err := productionDeps(shape.Order{Loop: loop, Project: project})
		if err != nil {
			t.Fatal(err)
		}
		if (d.Formal != nil) != on || (d.CheckFormal != nil) != on || (d.CheckSkipped != nil) != on {
			t.Fatalf("%q: %v", written, d.Formal)
		}
		if !on {
			continue
		}
		if run, skip := d.Formal.Open(context.Background(), project, "r1-t-0", 1); skip != wrap.SkipNoPlugin || run.Dir != "" {
			t.Fatalf("claude 互換でない起動の文で %q %q", skip, run.Dir)
		}
	}
}

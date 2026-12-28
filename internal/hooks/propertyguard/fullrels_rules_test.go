//declscope:core

package propertyguard

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/hooks/hookio"
)

// WHY: 無作為に引くと表のどれかを一度も見ない回があるので、表の全件と書き方の全組を毎回回す
func TestEveryFullRefuseFileIsDeniedByBashAsByWrite(t *testing.T) {
	root := tree(t)
	for _, rel := range fullRels {
		if !denied(write(t, root, rel, "x")) {
			t.Errorf("%s: Write を断らない", rel)
		}
		for _, form := range []string{rel, "./" + rel, filepath.Join(root, rel)} {
			for _, command := range []string{"cp /tmp/new " + form, "mv /tmp/new " + form, "echo x > " + form,
				"echo x | tee " + form, "rm " + form, "go run ./cmd/loopctl dev budget && cp /tmp/new " + form} {
				if !denied(bash(t, root, command)) {
					t.Errorf("%q: Bash を断らない（Write は断る）", command)
				}
			}
		}
	}
}

func TestEveryFullRefuseFileIsDeniedByBashFromItsOwnFolder(t *testing.T) {
	root := tree(t)
	for _, rel := range fullRels {
		dir, base := filepath.Dir(rel), filepath.Base(rel)
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
		for _, c := range []struct{ cwd, command string }{{filepath.Join(root, dir), "cp /tmp/new " + base},
			{filepath.Join(root, dir), "echo x | tee ./" + base}, {root, "cd " + dir + " && cp /tmp/new " + base},
			{root, "cd " + filepath.Dir(dir) + "; cd " + filepath.Base(dir) + "; rm " + base}, {root, "git -C " + dir + " checkout " + base}} {
			if out := decide(t, map[string]any{"tool_name": "Bash", "cwd": c.cwd, "tool_input": map[string]any{"command": c.command}}, hookio.Env{}); !denied(out) {
				t.Errorf("cwd %s の %q: Bash を断らない", c.cwd, c.command)
			}
		}
	}
	for _, c := range []struct{ cwd, command string }{{root, "(cd tools/gorules && go run . -root ../..)"}, {root, "cd internal && go build ./..."},
		{filepath.Join(root, "tools/gorules"), "go vet ./... && touch x.go"}, {filepath.Join(root, "internal/devtools/budget"), "cp /tmp/new budget_test_data.txt"}} {
		if out := decide(t, map[string]any{"tool_name": "Bash", "cwd": c.cwd, "tool_input": map[string]any{"command": c.command}}, hookio.Env{}); out != "" {
			t.Errorf("cwd %s の %q: 守るファイルに触れないのに断った: %q", c.cwd, c.command, out)
		}
	}
}

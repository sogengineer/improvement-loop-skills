//declscope:core

package check

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
)

func TestTheGuardRunsOnTheCommitsWithTheTestFromAfterTheFix(t *testing.T) {
	project, outside := t.TempDir(), t.TempDir()
	git := func(args ...string) string {
		cmd := exec.CommandContext(context.Background(), "git", append([]string{"-C", project, "-c", "user.name=t", "-c", "user.email=t@e", "-c", "commit.gpgsign=false"}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	write := func(rel, text string) {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(project, rel)), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(project, rel), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q", "-b", "main")
	write("code", "bad\n")
	git("add", ".")
	git("commit", "-q", "-m", "before")
	before := git("rev-parse", "HEAD")
	name := "TestGood;touch " + filepath.Join(outside, "pwned")
	write("code", "good\n")
	write("tests/guard.sh", "# "+name+"\ngrep -q good code\n")
	git("add", ".")
	git("commit", "-q", "-m", "after")
	after := git("rev-parse", "HEAD")
	c := NewChecks(nil, nil, nil, (&tickClock{}).Now, Commands{Guard: "sh <file> <name>", Project: project})
	g := result.Guard{File: "tests/guard.sh", Name: name}
	if ok, err := c.Guard(context.Background(), after, after, g); !ok || err != nil {
		t.Fatalf("直した後で通らない %v %v", ok, err)
	}
	if ok, err := c.Guard(context.Background(), before, after, g); ok || err != nil {
		t.Fatalf("直す前で落ちない %v %v", ok, err)
	}
	if _, err := os.Stat(filepath.Join(outside, "pwned")); err == nil {
		t.Fatal("試験の名をコマンドとして読んだ")
	}
	for _, bad := range []result.Guard{{File: "../x", Name: "TestGood"}, {File: "tests/guard.sh", Name: "TestMissing"}, {File: "tests/none.sh", Name: "TestGood"}} {
		if _, err := c.Guard(context.Background(), after, after, bad); err == nil {
			t.Errorf("%+v を回した", bad)
		}
	}
	unset := NewChecks(nil, nil, nil, (&tickClock{}).Now, Commands{Project: project})
	if _, err := unset.Guard(context.Background(), after, after, g); err == nil {
		t.Fatal("設定が無いのに回した")
	}
}

//declscope:core

package check

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
)

func TestWithoutATableTheCheckCommandIsOneGroup(t *testing.T) {
	cwd := t.TempDir()
	c := NewChecks(nil, nil, nil, (&tickClock{}).Now, Commands{Check: "test -f ok"})
	got, _, err := c.Plan(context.Background(), cwd)
	if err != nil || len(got) != 1 || got[0] != CommandName {
		t.Fatalf("%v %v", got, err)
	}
	if ok, _, err := c.Run(context.Background(), cwd, CommandName); ok || err == nil {
		t.Fatalf("落ちるはずの組 %v %v", ok, err)
	}
	if err := os.WriteFile(filepath.Join(cwd, "ok"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if ok, took, err := c.Run(context.Background(), cwd, CommandName); !ok || err != nil || took != 10 {
		t.Fatalf("通るはずの組 %v %v %v", ok, took, err)
	}
	none := NewChecks(nil, nil, nil, (&tickClock{}).Now, Commands{})
	if _, _, err := none.Plan(context.Background(), cwd); !errors.Is(err, ErrNoWay) {
		t.Fatalf("決め方が無いのに選んだ %v", err)
	}
}

func TestReadyNeedsATableOrACheckCommand(t *testing.T) {
	project := t.TempDir()
	if err := Ready(project, " "); !errors.Is(err, ErrNoWay) {
		t.Fatalf("どちらも無いのに通した %v", err)
	}
	if err := Ready(project, "make check"); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(project, "tools"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, "tools", "check-plan.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Ready(project, ""); err != nil || !HasTable(project) {
		t.Fatalf("表があるのに断った %v", err)
	}
}

func TestPrePublishRunsItsOwnCommandEvenWithATable(t *testing.T) {
	cwd := t.TempDir()
	run := script(t, "exit 7")
	c := NewChecks([]string{"unused"}, []string{run}, nil, (&tickClock{}).Now, Commands{PrePublish: "touch pre"})
	if ok, _, err := c.Run(context.Background(), cwd, PrePublishName); !ok || err != nil {
		t.Fatalf("%v %v", ok, err)
	}
	if _, err := os.Stat(filepath.Join(cwd, "pre")); err != nil {
		t.Fatal("PR の前の検査のコマンドを作業の場所で回していない")
	}
	if ok, _, err := c.Run(context.Background(), cwd, "GO1"); ok || err == nil {
		t.Fatal("表の組を表の run で回していない")
	}
}

func TestBaselineRunsTheCheckCommandOnTheMainContents(t *testing.T) {
	project := t.TempDir()
	git := func(args ...string) {
		cmd := exec.CommandContext(context.Background(), "git", append([]string{"-C", project, "-c", "user.name=t", "-c", "user.email=t@e", "-c", "commit.gpgsign=false"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	git("init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(project, "a"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	git("add", "a")
	git("commit", "-q", "-m", "a")
	if err := os.WriteFile(filepath.Join(project, "loose"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	cmds := Commands{Check: "test -f a && test ! -f loose", Baseline: true, Project: project, MainRef: "main"}
	c := NewChecks(nil, nil, nil, (&tickClock{}).Now, cmds)
	if ok, _, err := c.Run(context.Background(), project, BaselineName); !ok || err != nil {
		t.Fatalf("main の中身で回していない %v %v", ok, err)
	}
	cmds.Baseline = false
	off := NewChecks(nil, nil, nil, (&tickClock{}).Now, cmds)
	if _, ok := off.(*checks).named(BaselineName); ok {
		t.Fatal("baseline-check が偽なのに基本の検証の名を持つ")
	}
}

func TestWithoutATableTheBuildFollowsTheCheck(t *testing.T) {
	c := NewChecks(nil, nil, nil, (&tickClock{}).Now, Commands{Check: "true", Build: "touch built", Prepare: "touch prepared"})
	got, _, err := c.Plan(context.Background(), t.TempDir())
	if err != nil || len(got) != 2 || got[0] != CommandName || got[1] != BuildName {
		t.Fatalf("%v %v", got, err)
	}
	cwd := t.TempDir()
	if ok, _, err := c.Run(context.Background(), cwd, BuildName); !ok || err != nil {
		t.Fatalf("%v %v", ok, err)
	}
	if _, err := os.Stat(filepath.Join(cwd, "built")); err != nil {
		t.Fatal("ビルドのコマンドを回していない")
	}
	if ok, _, err := c.Run(context.Background(), cwd, PrepareName); !ok || err != nil || slices.Contains(got, PrepareName) {
		t.Fatalf("準備のコマンドを名で回せないか、検査の組に入った: %v %v %v", ok, err, got)
	}
	if _, err := os.Stat(filepath.Join(cwd, "prepared")); err != nil {
		t.Fatal("準備のコマンドを回していない")
	}
}

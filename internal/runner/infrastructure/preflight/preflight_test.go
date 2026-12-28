//go:build unix

package preflight

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/sogengineer/improvement-loop-skills/internal/runner/domain"
)

// WHY: 手元の git の設定（core.hooksPath など）に左右されず、試験の作ったフックだけが効くようにする
func preflightEnv(extra ...string) []string {
	return append(append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com"), extra...)
}

func preflightGit(t *testing.T, env []string, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = env
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
}

// WHY: 対象の pre-push フックは数分かかることがあり、空打ちで流すと時間切れになる
func TestPushDryRunDoesNotRunTheProjectsPrePushHook(t *testing.T) {
	dir, env := t.TempDir(), preflightEnv()
	project, origin, hooks := filepath.Join(dir, "project"), filepath.Join(dir, "origin.git"), filepath.Join(dir, "hooks")
	preflightGit(t, env, dir, "init", "-q", "--bare", origin)
	preflightGit(t, env, dir, "init", "-q", project)
	preflightGit(t, env, project, "commit", "-q", "--allow-empty", "-m", "初め")
	preflightGit(t, env, project, "remote", "add", "origin", origin)
	if err := os.MkdirAll(hooks, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(hooks, "pre-push"), []byte("#!/bin/sh\necho 対象の検査が流れた >&2\nexit 1\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	preflightGit(t, env, project, "config", "core.hooksPath", hooks)
	p := NewPreflight(Facts{ProjectDir: project, WorktreesDir: filepath.Join(dir, "worktrees"), PushBranch: "feature/loop-preflight-dry-run"}, "", env)
	if err := p.Try(context.Background(), domain.NewPreflightOperation(domain.PreflightPush)); err != nil {
		t.Fatalf("push の空打ちは対象の pre-push フックを流さずに通るはず: %v", err)
	}
}

func preflightPid(file string) (int, bool) {
	raw, err := os.ReadFile(file)
	pid, perr := strconv.Atoi(strings.TrimSpace(string(raw)))
	return pid, err == nil && perr == nil
}

// WHY: 孫が出力の管を受け継ぐので、子だけを止めると孫が終わるまで戻らない
func TestTimeLimitStopsGrandchildHoldingTheOutput(t *testing.T) {
	dir := t.TempDir()
	bin, pidFile, done := filepath.Join(dir, "bin"), filepath.Join(dir, "grandchild.pid"), filepath.Join(dir, "grandchild.done")
	if err := os.MkdirAll(bin, 0o700); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\nsh -c 'sleep 20; touch \"$1\"' _ \"" + done + "\" &\necho $! > \"" + pidFile + "\"\nwait\n"
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	p := NewPreflight(Facts{ProjectDir: dir, WorktreesDir: filepath.Join(dir, "worktrees")}, "", preflightEnv())
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var g errgroup.Group
	g.Go(func() error {
		defer cancel()
		for i := 0; i < 400; i++ {
			if _, ok := preflightPid(pidFile); ok {
				return nil
			}
			time.Sleep(25 * time.Millisecond)
		}
		return errors.New("孫が起きない")
	})
	tryErr := p.Try(ctx, domain.NewPreflightOperation(domain.PreflightAuth))
	if err := g.Wait(); err != nil {
		t.Fatal(err)
	}
	pid, _ := preflightPid(pidFile)
	t.Cleanup(func() {
		_ = syscall.Kill(pid, syscall.SIGKILL) // WHY: 止め損ねたときに試験の孫を残さない。居なければ ESRCH
	})
	if tryErr == nil {
		t.Fatal("時間切れの子は誤りで返るはず")
	}
	if _, err := os.Stat(done); err == nil {
		t.Fatal("時間切れの後も、出力の管を持つ孫が眠りを終えるまで待った")
	}
	for i := 0; syscall.Kill(pid, 0) == nil; i++ {
		if i == 200 {
			t.Fatal("時間切れの後も孫が残っている（子の組ごと止めていない）")
		}
		time.Sleep(25 * time.Millisecond)
	}
}

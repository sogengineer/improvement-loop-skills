//go:build unix

package bounded

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sync/errgroup"
)

func boundedPid(file string) (int, bool) {
	raw, err := os.ReadFile(file)
	pid, perr := strconv.Atoi(strings.TrimSpace(string(raw)))
	return pid, err == nil && perr == nil
}

// WHY: 子が出力の管を孫に渡して自分は待つ形。時間切れは孫が起きてから起こし、孫の眠りの長さはハングを止める安全網にだけ使う。合否は戻ったときの孫の生き死にで決める
func boundedRun(t *testing.T, start func(context.Context, string, ...string) *Cmd) (int, error) {
	t.Helper()
	pidFile := filepath.Join(t.TempDir(), "grandchild.pid")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cmd := start(ctx, "sh", "-c", `sleep 20 & echo $! > "$1"; wait`, "_", pidFile)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	var g errgroup.Group
	g.Go(func() error {
		defer cancel()
		for i := 0; i < 400; i++ {
			if _, ok := boundedPid(pidFile); ok {
				return nil
			}
			time.Sleep(25 * time.Millisecond)
		}
		return errors.New("孫が起きない")
	})
	runErr := cmd.Run()
	if err := g.Wait(); err != nil {
		t.Fatal(err)
	}
	pid, _ := boundedPid(pidFile)
	t.Cleanup(func() {
		_ = syscall.Kill(pid, syscall.SIGKILL) // WHY: 試験の孫を残さない。居なければ ESRCH
	})
	return pid, runErr
}

func boundedAlive(pid int) bool {
	return syscall.Kill(pid, 0) == nil
}

func TestCommandReturnsWhileTheGrandchildStillHoldsTheOutput(t *testing.T) {
	pid, err := boundedRun(t, Command)
	if err == nil {
		t.Fatal("時間切れの子は誤りで返るはず")
	}
	if !boundedAlive(pid) {
		t.Fatal("孫が眠りを終えるまで待ってから戻った")
	}
}

func TestGroupCommandStopsTheGrandchildOnTheTimeLimit(t *testing.T) {
	pid, err := boundedRun(t, GroupCommand)
	if err == nil {
		t.Fatal("時間切れの子は誤りで返るはず")
	}
	for i := 0; boundedAlive(pid); i++ {
		if i == 200 {
			t.Fatal("時間切れの後も孫が残っている（子の組ごと止めていない）")
		}
		time.Sleep(25 * time.Millisecond)
	}
}

func TestGroupCommandReportsAQuickSuccessAsSuccess(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if out, err := GroupCommand(ctx, "sh", "-c", "echo ok").Output(); err != nil || strings.TrimSpace(string(out)) != "ok" {
		t.Fatalf("すぐ終わる子は出力ごと通るはず: %q %v", out, err)
	}
}

func TestAChildThatExitsZeroSucceedsEvenIfAGrandchildHoldsTheOutput(t *testing.T) {
	for name, start := range map[string]func(context.Context, string, ...string) *Cmd{"Command": Command, "GroupCommand": GroupCommand} {
		pidFile := filepath.Join(t.TempDir(), "grandchild.pid")
		t.Cleanup(func() {
			if pid, ok := boundedPid(pidFile); ok {
				_ = syscall.Kill(pid, syscall.SIGKILL) // WHY: 試験の孫を残さない。居なければ ESRCH
			}
		})
		out, err := start(context.Background(), "sh", "-c", `sleep 20 & echo $! > "$1"; echo ok`, "_", pidFile).Output()
		if err != nil || strings.TrimSpace(string(out)) != "ok" {
			t.Fatalf("%s: 終了コード0の子は出力ごと通るはず: %q %v", name, out, err)
		}
	}
}

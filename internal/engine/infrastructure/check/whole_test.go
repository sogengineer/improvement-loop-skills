//go:build unix

//declscope:core

package check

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

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/clock"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/oslock"
	"golang.org/x/sync/errgroup"
)

const (
	wholeHelper = "CHECK_WHOLE_HELPER"
	// WHY: 孫を残して待つ形。孫の眠りはハングを止める安全網で、合否には使わない
	wholeLeaves = `sleep 30 & echo $! > pid; wait`
)

func wholeOf(t *testing.T, command string) (wrap.CheckPort, string, string) {
	t.Helper()
	dir := t.TempDir()
	slots := filepath.Join(dir, "go-runner")
	c := NewChecks(nil, nil, nil, (&tickClock{}).Now, Commands{Output: filepath.Join(dir, "out.log"),
		Whole: Whole{Command: command, SlotDir: slots, Slots: 1, Wait: clock.Wait}})
	return c, dir, filepath.Join(slots, "check-slot.0.lock")
}

func wholePid(t *testing.T, path string) int {
	t.Helper()
	var pid int
	wholeUntil(t, "孫が起きる", func() bool {
		raw, err := os.ReadFile(path)
		n, perr := strconv.Atoi(strings.TrimSpace(string(raw)))
		pid = n
		return err == nil && perr == nil
	})
	t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) }) // WHY: 試験の孫を残さない
	return pid
}

func wholeUntil(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for i := 0; !ok(); i++ {
		if i == 400 {
			t.Fatalf("%s を待てない", what)
		}
		time.Sleep(25 * time.Millisecond)
	}
}

func wholeGone(t *testing.T, pid int, slot string) {
	t.Helper()
	wholeUntil(t, "孫が止まる", func() bool { return syscall.Kill(pid, 0) != nil })
	wholeUntil(t, "空きが戻る", func() bool { return !oslock.Held(slot) })
}

func TestTheWholeCommandLeavesNoProcessAndGivesTheSlotBack(t *testing.T) {
	c, dir, slot := wholeOf(t, `sleep 30 & echo $! > pid; echo ok`)
	passed, _, err := c.Run(context.Background(), dir, WholeName)
	if err != nil || !passed {
		t.Fatalf("%v %v", passed, err)
	}
	wholeGone(t, wholePid(t, filepath.Join(dir, "pid")), slot)
}

func TestStoppingTheWholeCommandStopsTheGrandchildAndIsNotAViolation(t *testing.T) {
	c, dir, slot := wholeOf(t, wholeLeaves)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var running errgroup.Group
	running.Go(func() error {
		_, _, err := c.Run(ctx, dir, WholeName)
		return err
	})
	pid := wholePid(t, filepath.Join(dir, "pid"))
	if !oslock.Held(slot) {
		t.Fatal("走っている間に空きを持っていない")
	}
	cancel()
	err := running.Wait()
	var exit wrap.CheckExitError
	if err == nil || errors.As(err, &exit) {
		t.Fatalf("止めたのを違反と読んだ: %v", err)
	}
	wholeGone(t, pid, slot)
}

func TestTheWatcherKeepsTheSlotAfterTheWrapperDropsItAndStopsTheGroupWhenThePipeCloses(t *testing.T) {
	dir := t.TempDir()
	lock := filepath.Join(dir, "lock")
	slot, err := oslock.TryLock(lock)
	if err != nil {
		t.Fatal(err)
	}
	alive, held, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("/bin/sh", "-c", watched, "_", wholeLeaves)
	cmd.Dir, cmd.SysProcAttr, cmd.ExtraFiles = dir, &syscall.SysProcAttr{Setpgid: true}, []*os.File{alive, slot}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	pid := wholePid(t, filepath.Join(dir, "pid"))
	if err := errors.Join(alive.Close(), slot.Close()); err != nil {
		t.Fatal(err)
	}
	if !oslock.Held(lock) {
		t.Fatal("包みが手放したら空きが戻った。残るコマンドと次の検査が重なる")
	}
	if err := held.Close(); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Wait() // WHY: 組ごと止まるので、終了は誤りになる
	wholeGone(t, pid, lock)
}

func TestTheCommandIsNotHandedThePipeOrTheLock(t *testing.T) {
	c, dir, _ := wholeOf(t, `if (: >&4) 2>/dev/null || (: <&3) 2>/dev/null; then exit 1; fi`)
	if passed, _, err := c.Run(context.Background(), dir, WholeName); err != nil || !passed {
		t.Fatalf("コマンドに管かロックが渡った: %v %v", passed, err)
	}
}

// WHY: 包みがランナーに強制終了されたときを、試験の実行ファイルの子で再現する
func TestKillingTheWrapperStopsTheCommand(t *testing.T) {
	if dir := os.Getenv(wholeHelper); dir != "" {
		c := NewChecks(nil, nil, nil, (&tickClock{}).Now, Commands{Whole: Whole{Command: wholeLeaves, SlotDir: filepath.Join(dir, "go-runner"), Slots: 1, Wait: clock.Wait}})
		_, _, _ = c.Run(context.Background(), dir, WholeName) // WHY: 親が SIGKILL するまで戻らない
		return
	}
	dir := t.TempDir()
	helper := exec.Command(os.Args[0], "-test.run=^TestKillingTheWrapperStopsTheCommand$")
	helper.Env = append(os.Environ(), wholeHelper+"="+dir)
	if err := helper.Start(); err != nil {
		t.Fatal(err)
	}
	pid := wholePid(t, filepath.Join(dir, "pid"))
	if err := helper.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = helper.Wait() // WHY: 止めた子の終了は誤りになる
	wholeGone(t, pid, filepath.Join(dir, "go-runner", "check-slot.0.lock"))
}

func TestTheWholeCommandWaitsForAFreeSlot(t *testing.T) {
	c, dir, slot := wholeOf(t, "touch ran")
	if err := os.MkdirAll(filepath.Dir(slot), 0o700); err != nil {
		t.Fatal(err)
	}
	other, err := oslock.TryLock(slot)
	if err != nil {
		t.Fatal(err)
	}
	waited := 0
	whole := &c.(*checks).cmds.Whole
	whole.Wait = func(context.Context, domain.Span) error {
		if _, err := os.Stat(filepath.Join(dir, "ran")); err == nil {
			t.Fatal("空きが無いのに走った")
		}
		if waited++; waited == 3 {
			return other.Close()
		}
		return nil
	}
	if passed, _, err := c.Run(context.Background(), dir, WholeName); err != nil || !passed || waited != 3 {
		t.Fatalf("%v %v %d", passed, err, waited)
	}
}

func TestTheWholeCommandIsSkippedWhenNoSlotFreesOrTheLeaseIsOver(t *testing.T) {
	c, dir, slot := wholeOf(t, "touch ran")
	whole := &c.(*checks).cmds.Whole
	if err := os.MkdirAll(filepath.Dir(slot), 0o700); err != nil {
		t.Fatal(err)
	}
	other, err := oslock.TryLock(slot)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = other.Close() }() // WHY: 試験の後の片付け
	whole.Wait = func(context.Context, domain.Span) error { return context.DeadlineExceeded }
	var exit wrap.CheckExitError
	if _, _, err := c.Run(context.Background(), dir, WholeName); err == nil || errors.As(err, &exit) {
		t.Fatalf("空きが無い: %v", err)
	}
	whole.Until = 1
	if _, _, err := c.Run(context.Background(), dir, WholeName); err == nil || errors.As(err, &exit) {
		t.Fatalf("リースの残りが無い: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "ran")); err == nil {
		t.Fatal("回せないのに走った")
	}
}

func TestOnlyAFailingCommandIsAViolation(t *testing.T) {
	for command, violation := range map[string]bool{"echo 'a.go:3: 多い'; exit 1": true, "exit 126": false, "/no/such/command": false} {
		c, dir, _ := wholeOf(t, command)
		passed, _, err := c.Run(context.Background(), dir, WholeName)
		var exit wrap.CheckExitError
		if passed || err == nil || errors.As(err, &exit) != violation {
			t.Fatalf("%s: %v %v", command, passed, err)
		}
		if violation {
			kept, readErr := os.ReadFile(filepath.Join(dir, "out.log"))
			if readErr != nil || !strings.Contains(string(kept), "a.go:3") || message.FromError(err).In(message.Japanese) != WholeName+" が落ちた（終了コード 1）: a.go:3: 多い" {
				t.Fatalf("違反の行か全文が残らない: %v %q %v", err, kept, readErr)
			}
		}
	}
}

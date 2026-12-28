//go:build unix

//declscope:core

package signal

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/oslock"
)

const slotChildEnv = "LOOP_TEST_SLOT_CHILD"

func TestMain(m *testing.M) {
	if os.Getenv(slotChildEnv) == "" {
		os.Exit(m.Run())
	}
	if err := slotChild(); err != nil {
		panic(err)
	}
}

func slotChild() error {
	freeSlot, err := Wait()
	if err != nil {
		return err
	}
	if err := exec.Command("sleep", "20").Start(); err != nil {
		return err
	}
	for _, act := range []func(){func() {}, freeSlot} {
		act()
		if _, err := os.Stdout.Write([]byte{'x'}); err != nil {
			return err
		}
		if _, err := io.ReadFull(os.Stdin, make([]byte, 1)); err != nil {
			return err
		}
	}
	return nil
}

func TestFreeingTheSlotLeavesTheLockOfAParentThatIsNotTheRunner(t *testing.T) {
	path := filepath.Join(t.TempDir(), "parent.lock")
	mine, err := oslock.TryLock(path)
	if err != nil {
		t.Fatal(err)
	}
	null, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(os.Args[0])
	cmd.Env, cmd.ExtraFiles, cmd.Stdin = append(os.Environ(), slotChildEnv+"=1"), []*os.File{null, mine}, strings.NewReader("xx")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL); err != nil {
			t.Log(err)
		}
	})
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
	if !oslock.Held(path) {
		t.Fatal("ランナーでない親のロックを、子が外した")
	}
	if err := mine.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestTheSlotIsHeldByTheChildAloneAndComesBackWhenItIsFreedOrKilled(t *testing.T) {
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, killed := range []bool{false, true} {
		path := filepath.Join(t.TempDir(), "slot.lock")
		slot, err := oslock.TryLock(path)
		must(err)
		held, signal, err := os.Pipe()
		must(err)
		cmd := exec.Command(os.Args[0])
		cmd.Env, cmd.ExtraFiles = append(os.Environ(), slotChildEnv+"=1"), []*os.File{held, slot}
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		in, err := cmd.StdinPipe()
		must(err)
		out, err := cmd.StdoutPipe()
		must(err)
		must(cmd.Start())
		t.Cleanup(func() {
			if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL); err != nil {
				t.Log(err)
			}
		})
		_, err = signal.Write([]byte{goSignal})
		must(err)
		must(held.Close())
		must(slot.Close())
		_, err = io.ReadFull(out, make([]byte, 1))
		must(err)
		if !oslock.Held(path) {
			t.Fatal("子が動いているのに空いている")
		}
		if killed {
			must(cmd.Process.Kill())
		} else {
			_, err = in.Write([]byte{'x'})
			must(err)
			_, err = io.ReadFull(out, make([]byte, 1))
			must(err)
		}
		for i := 0; i < 100 && oslock.Held(path); i++ {
			time.Sleep(10 * time.Millisecond)
		}
		if oslock.Held(path) {
			t.Fatalf("孫が残っていると空きが戻らない（子を止めた: %v）", killed)
		}
	}
}

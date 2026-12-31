//go:build unix

//declscope:core

package makework

import (
	"bufio"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/clock"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/oslock"
)

const (
	detachEnv  = "MAKEWORK_DETACH_DIR"
	pollStep   = 50 * time.Millisecond
	pollRounds = 600
)

// WHY: 合否は出来事で決める。回数の上限はハングを止める安全網にだけ使う
func eventually(t *testing.T, what string, done func() bool) {
	t.Helper()
	for range [pollRounds]struct{}{} {
		if done() {
			return
		}
		clock.Sleep(pollStep)
	}
	t.Fatal("起きない: " + what)
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return !errors.Is(err, fs.ErrNotExist)
}

func executable(t *testing.T, path, body string) {
	t.Helper()
	write(t, path, body)
	if err := os.Chmod(path, 0o700); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// WHY: 下の試験が、起こす側のプロセスとして起こす
func TestDetachingParent(t *testing.T) {
	dir := os.Getenv(detachEnv)
	if dir == "" {
		t.Skip("別のプロセスとして起こされたときだけ動く")
	}
	lock, err := oslock.TryLock(filepath.Join(dir, workLock))
	if err != nil {
		t.Fatal(err)
	}
	if err := detach(os.Args[0], []string{"-test.run=^TestDetachedChild$"}, dir, filepath.Join(dir, "log"), lock); err != nil {
		t.Fatal(err)
	}
	if err := lock.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stdout.WriteString("started\n"); err != nil {
		t.Fatal(err)
	}
	eventually(t, "親が止められる", func() bool { return exists(filepath.Join(dir, "never")) })
}

func TestDetachedChild(t *testing.T) {
	dir := os.Getenv(detachEnv)
	if dir == "" {
		t.Skip("別のプロセスとして起こされたときだけ動く")
	}
	if inheritedLock(filepath.Join(dir, workLock)) == nil {
		t.Fatal("ロックを受け取っていない")
	}
	eventually(t, "go", func() bool { return exists(filepath.Join(dir, "go")) })
	write(t, filepath.Join(dir, "done"), "")
}

func TestTheWorkOutlivesTheGroupThatStartedItAndHoldsTheLockOnReturn(t *testing.T) {
	dir := t.TempDir()
	parent := exec.Command(os.Args[0], "-test.run=^TestDetachingParent$")
	parent.Env = append(os.Environ(), detachEnv+"="+dir)
	parent.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	out, err := parent.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := parent.Start(); err != nil {
		t.Fatal(err)
	}
	line, err := bufio.NewReader(out).ReadString('\n')
	if err != nil || line != "started\n" {
		t.Fatal(line, err)
	}
	if !oslock.Held(filepath.Join(dir, workLock)) {
		t.Fatal("戻った時点で作業のロックが持たれていない")
	}
	if err := syscall.Kill(-parent.Process.Pid, syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	_ = parent.Wait() // WHY: 止めたので誤りで終わる
	write(t, filepath.Join(dir, "go"), "")
	eventually(t, "done", func() bool { return exists(filepath.Join(dir, "done")) })
	eventually(t, "ロックが空く", func() bool { return !oslock.Held(filepath.Join(dir, workLock)) })
}

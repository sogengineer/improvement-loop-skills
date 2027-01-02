//go:build unix

//declscope:namespace process

package process

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/runner/application"
	"github.com/sogengineer/improvement-loop-skills/internal/runner/infrastructure/clock"
)

func processLeaver(t *testing.T, script string) (application.Child, application.ProcessPort, string) {
	t.Helper()
	dir := t.TempDir()
	null, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = null.Close() // WHY: 読むだけの空の口
	})
	left := filepath.Join(dir, "left.pid")
	port := &processes{dir: dir, clock: clock.NewClock(), own: map[int]*child{}, language: message.Japanese}
	made, err := port.spawn([]string{"sh", "-c", script, "sh", left}, dir, "", 1, null, null, null, filepath.Join(dir, "out"))
	if err != nil {
		t.Fatal(err)
	}
	pgid := made.Group().Pgid()
	t.Cleanup(func() {
		_ = syscall.Kill(-pgid, syscall.SIGKILL) // WHY: 試験で起こした自分の組だけを止める。もう居なければ ESRCH
	})
	return made, port, left
}

func processLeft(t *testing.T, path string) int {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil || pid <= 0 {
		t.Fatalf("残したプロセスの番号が読めない: %q", b)
	}
	t.Cleanup(func() {
		_ = syscall.Kill(pid, syscall.SIGKILL) // WHY: 試験の子が残した物だけを止める。もう居なければ ESRCH
	})
	return pid
}

func processAlive(pid int) bool {
	state, err := processPsField(pid, "stat=")
	return err == nil && !strings.HasPrefix(state, "Z")
}

// WHY: 子が「回収待ちかを見る」と「回収する」の間に終わる順番は、終わる時をずらして何度も起こさないと当たらない
func TestAnEndedChildNeverLeavesItsGroupRunning(t *testing.T) {
	for i := 0; i < 80; i++ {
		c, _, left := processLeaver(t, fmt.Sprintf(`sleep 30 & echo $! > "$1"; sleep 0.%03d`, 20+i%40))
		_ = c.Release() // WHY: 子は合図を読まないので、先に終わっていれば送れないだけ
		wall := clock.NewClock()
		for deadline := wall.Now().Add(domain.Minute / 3); ; {
			if _, ended := c.Ended(); ended {
				break
			}
			if wall.Now() > deadline {
				t.Fatal("子の終わりが聞こえない")
			}
		}
		member := processLeft(t, left)
		if !processWait(t, func() bool { return !processAlive(member) }) {
			t.Fatalf("%d 回目: 子の終わりを聞いた後も、同じ組のプロセス %d が動いている", i+1, member)
		}
	}
}

func TestAProcessOutsideTheGroupSurvivesTheEndAndTheStop(t *testing.T) {
	c, port, left := processLeaver(t, `perl -e 'setpgrp(0,0); open F, ">", $ARGV[0]; print F $$; close F; exec "sleep", "30"' "$1" & while [ ! -s "$1" ]; do sleep 0.01; done`)
	group := c.Group()
	_ = c.Release() // WHY: 子は合図を読まないので、先に終わっていれば送れないだけ
	if !processWait(t, func() bool { _, ended := c.Ended(); return ended }) {
		t.Fatal("子が終わらない")
	}
	outsider := processLeft(t, left)
	if _, err := port.StopGroup(group); err != nil {
		t.Fatal(err)
	}
	if !processAlive(outsider) {
		t.Fatalf("組の外のプロセス %d を止めた", outsider)
	}
}

func TestStopGroupReportsAGroupItCannotConfirmGone(t *testing.T) {
	dir := t.TempDir()
	pidfile := filepath.Join(dir, "member.pid")
	cmd := exec.Command("sh", "-c", `sleep 30 & echo $! > `+pidfile)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	pgid := cmd.Process.Pid
	started, err := processStartedAt(pgid)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = syscall.Kill(-pgid, syscall.SIGKILL) // WHY: 試験で起こした自分の組だけを止める。もう居なければ ESRCH
	})
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
	var member int
	if !processWait(t, func() bool {
		b, err := os.ReadFile(pidfile)
		if err != nil {
			return false
		}
		member, err = strconv.Atoi(strings.TrimSpace(string(b)))
		return err == nil && member > 0
	}) {
		t.Fatal("同じ組のプロセスが起きない")
	}
	port := NewProcesses(dir, "", nil, clock.NewClock(), message.Japanese)
	stopped, err := port.StopGroup(domain.NewGroup(pgid, started))
	if err == nil && (!stopped || syscall.Kill(member, 0) == nil) {
		t.Fatalf("頭の居ない組が残るのに、確かめられないと返さない: 止めた %v・同じ組のプロセス %d が生きている %v", stopped, member, syscall.Kill(member, 0) == nil)
	}
}

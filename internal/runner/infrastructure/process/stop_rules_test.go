//go:build unix

//declscope:namespace process

package process

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/runner/infrastructure/clock"
)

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

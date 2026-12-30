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
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/runner/application"
	"github.com/sogengineer/improvement-loop-skills/internal/runner/infrastructure/clock"
)

// WHY: ランナーは合図の管を3番の口で渡す。偽の包みも3番から読まないと合図を受け取れない
func processStart(t *testing.T, script string) (*child, string) {
	t.Helper()
	dir := t.TempDir()
	self := filepath.Join(dir, "loopctl")
	body := "#!/bin/sh\n[ \"$(head -c1 <&3)\" = g ] || exit 3\ncd \"$(dirname \"$3\")\" || exit 9\n" + script + "\n"
	if err := os.WriteFile(self, []byte(body), 0o700); err != nil {
		t.Fatal(err)
	}
	port := NewProcesses(filepath.Join(dir, "lanes"), self, os.Environ(), clock.NewClock(), message.Japanese)
	held, err := port.StartHeld(application.LaunchSpec{Lane: "r1/a", Cwd: dir, Token: 1, Order: filepath.Join(dir, "order.json"), Result: filepath.Join(dir, "reply.md")})
	if err != nil {
		t.Fatal(err)
	}
	c := held.(*child)
	t.Cleanup(func() {
		_ = syscall.Kill(-c.pid, syscall.SIGKILL) // WHY: 試験で起こした自分の組だけを止める。もう居なければ ESRCH
		c.reap()
	})
	return c, dir
}

func processWait(t *testing.T, done func() bool) bool {
	t.Helper()
	for i := 0; i < 200; i++ {
		if done() {
			return true
		}
		time.Sleep(25 * time.Millisecond)
	}
	return false
}

func TestEndedChildCarriesWhyItFailed(t *testing.T) {
	c, _ := processStart(t, "echo 出し口に断られた >&2; exit 1")
	if err := c.Release(); err != nil {
		t.Fatal(err)
	}
	var end application.ChildEnd
	if !processWait(t, func() bool { var ok bool; end, ok = c.Ended(); return ok }) || end.ReplyWritten || end.Tail != "出し口に断られた" {
		t.Fatalf("終わりに理由が付かない: %+v", end)
	}
}

func TestHeldChildStartsOnlyAfterTheSignal(t *testing.T) {
	c, dir := processStart(t, "echo 返答 > reply.md; echo started > started")
	marker := filepath.Join(dir, "started")
	if processWait(t, func() bool { _, err := os.Stat(marker); return err == nil }) {
		t.Fatal("合図の前に子が始めた")
	}
	if err := c.Release(); err != nil {
		t.Fatal(err)
	}
	var end application.ChildEnd
	if !processWait(t, func() bool { var ok bool; end, ok = c.Ended(); return ok }) || !end.ReplyWritten {
		t.Fatalf("合図の後に始めて返答を書いて終わるはず: %+v", end)
	}
}

func TestHeldChildExitsWhenTheRunnerIsGone(t *testing.T) {
	c, dir := processStart(t, "echo started > started")
	if err := c.signal.Close(); err != nil {
		t.Fatal(err)
	}
	if !processWait(t, func() bool { _, ok := c.Ended(); return ok }) {
		t.Fatal("管が閉じたら子は終わるはず")
	}
	if _, err := os.Stat(filepath.Join(dir, "started")); err == nil {
		t.Fatal("合図を受けていない子が始めた")
	}
}

func TestStopGroupSparesAGroupWithAnotherStartTime(t *testing.T) {
	c, _ := processStart(t, "sleep 30")
	if err := c.Release(); err != nil {
		t.Fatal(err)
	}
	port := NewProcesses(t.TempDir(), "", nil, clock.NewClock(), message.Japanese)
	if stopped, err := port.StopGroup(domain.NewGroup(c.pid, "Thu Jan  1 00:00:00 1970")); stopped || err != nil {
		t.Fatalf("時刻の違う組を止めた: %v %v", stopped, err)
	}
	if _, ok := c.Ended(); ok {
		t.Fatal("時刻の違う組の子が終わった")
	}
	if stopped, err := port.StopGroup(c.Group()); !stopped || err != nil {
		t.Fatalf("記録した組は止まるはず: %v %v", stopped, err)
	}
	if !processWait(t, func() bool { _, ok := c.Ended(); return ok }) {
		t.Fatal("止めた子は終わるはず")
	}
}

// WHY: 前のランナーの子は止める側が回収できないので、頭を回収せずゾンビのまま止める
func TestStopGroupKillsMembersThatIgnoreTerm(t *testing.T) {
	dir := t.TempDir()
	pidfile := filepath.Join(dir, "member.pid")
	script := `sh -c 'trap "" TERM; echo $$ > ` + pidfile + `; while :; do sleep 0.2; done' & trap 'exit 0' TERM; while :; do sleep 0.1; done`
	cmd := exec.Command("sh", "-c", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	pgid := cmd.Process.Pid
	t.Cleanup(func() {
		_ = syscall.Kill(-pgid, syscall.SIGKILL) // WHY: 試験で起こした自分の組だけを止める。もう居なければ ESRCH
		_ = cmd.Wait()                           // WHY: 頭を回収するだけ。止めた後の終わり方は見ない
	})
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
	started, err := processStartedAt(pgid)
	if err != nil {
		t.Fatal(err)
	}
	port := NewProcesses(dir, "", nil, clock.NewClock(), message.Japanese)
	if stopped, err := port.StopGroup(domain.NewGroup(pgid, started)); !stopped || err != nil {
		t.Fatalf("組を止められない: %v %v", stopped, err)
	}
	if syscall.Kill(member, 0) == nil && !processZombie(member) {
		t.Fatalf("止めたと返したのに、SIGTERM を無視する同じ組のプロセス %d が生きている", member)
	}
}

func TestTheStepWrapperIsStartedWithTheOrderAndWaitsForTheSignal(t *testing.T) {
	dir := t.TempDir()
	self := filepath.Join(dir, "loopctl")
	body := "#!/bin/sh\n[ \"$1 $2\" = \"step --order\" ] || exit 9\nhead -c1 <&3 >/dev/null\necho '{}' > \"$(dirname \"$3\")/out.json\"\n"
	if err := os.WriteFile(self, []byte(body), 0o700); err != nil {
		t.Fatal(err)
	}
	order := filepath.Join(dir, "steps", "r1-t.1.order.json")
	if err := os.MkdirAll(filepath.Dir(order), 0o700); err != nil {
		t.Fatal(err)
	}
	result := filepath.Join(dir, "steps", "out.json")
	port := NewProcesses(filepath.Join(dir, "lanes"), self, os.Environ(), clock.NewClock(), message.Japanese)
	held, err := port.StartHeld(application.LaunchSpec{Lane: "r1/t", Cwd: "/no/such/worktree", Token: 1, Order: order, Result: result})
	if err != nil {
		t.Fatal(err)
	}
	c := held.(*child)
	t.Cleanup(func() {
		_ = syscall.Kill(-c.pid, syscall.SIGKILL) // WHY: 試験で起こした自分の組だけを止める。もう居なければ ESRCH
		c.reap()
	})
	if processWait(t, func() bool { _, err := os.Stat(result); return err == nil }) {
		t.Fatal("合図の前に包みが始めた")
	}
	if err := c.Release(); err != nil {
		t.Fatal(err)
	}
	var end application.ChildEnd
	if !processWait(t, func() bool { var ok bool; end, ok = c.Ended(); return ok }) || !end.ReplyWritten {
		t.Fatalf("包みの結果のファイルが見えない: %+v", end)
	}
}

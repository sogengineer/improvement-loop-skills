//go:build unix

//declscope:namespace process

package process

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/runner/application"
)

const (
	processStopWait = 2 * time.Second
	processStopPoll = 50 * time.Millisecond
	//declscope:shared // WHY: 包みはこの字を合図として待つので、片方だけ変えると子が始まらない
	processGoSignal = 'g'
)

type processes struct {
	dir      string
	self     string
	env      []string
	clock    application.Clock
	own      map[int]*child
	language message.Language
}

func NewProcesses(dir, self string, env []string, clock application.Clock, l message.Language) application.ProcessPort {
	return &processes{dir: dir, self: self, env: env, clock: clock, own: map[int]*child{}, language: l}
}

// WHY: テーマの worktree は包みが作るのでまだ無い。spec.Cwd を作業のフォルダにすると起こせない
func (p *processes) StartHeld(spec application.LaunchSpec) (application.Child, error) {
	if err := os.MkdirAll(p.dir, 0o700); err != nil {
		return nil, message.Errorf("子の出力のフォルダを作れない: %w", "Cannot create the child process output folder: %w", err)
	}
	stem := filepath.Join(p.dir, fmt.Sprintf("%s.%d", strings.ReplaceAll(spec.Lane, "/", "-"), spec.Token))
	in, err := os.Open(os.DevNull)
	if err != nil {
		return nil, message.Errorf("空の標準入力を開けない: %w", "Cannot open an empty standard input: %w", err)
	}
	defer func() {
		_ = in.Close() // WHY: 子が同じ口を持ち続けるので、親の側を閉じる誤りは子に響かない
	}()
	out, err := os.OpenFile(stem+".out", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, message.Errorf("子の出力を開けない: %w", "Cannot open the child process output: %w", err)
	}
	defer func() {
		_ = out.Close() // WHY: 子が同じ出力を持ち続けるので、親の側を閉じる誤りは子に響かない
	}()
	slot, ok := spec.Slot.(*os.File)
	if !ok {
		slot = in
	}
	return p.spawn([]string{p.self, "step", "--order", spec.Order}, filepath.Dir(spec.Order), spec.Result, spec.Token, in, out, slot, stem+".out")
}

func (p *processes) spawn(argv []string, cwd, result string, token int64, in, out, slot *os.File, output string) (application.Child, error) {
	held, signal, err := os.Pipe()
	if err != nil {
		return nil, message.Errorf("合図の管を作れない: %w", "Cannot create the signal pipe: %w", err)
	}
	defer func() {
		_ = held.Close() // WHY: 待つ側の端は子が持つ。親の側を閉じる誤りは合図に響かない
	}()
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir, cmd.Stdin, cmd.Stdout, cmd.Stderr, cmd.Env = cwd, in, out, out, p.env
	cmd.ExtraFiles = []*os.File{held, slot}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		_ = signal.Close() // WHY: 起こせなかったので、管を閉じる誤りより起こせなかった理由を返す
		return nil, message.Errorf("子を起こせない: %w", "Cannot launch the child process: %w", err)
	}
	pid := cmd.Process.Pid
	started, err := processStartedAt(pid)
	if err != nil {
		_ = signal.Close() // WHY: 合図を送らずに閉じれば、子は始めずに終わる
		return nil, message.Errorf("起こした子の始まりの時刻を読めない: %w", "Cannot read the start time of the launched child process: %w", err)
	}
	c := &child{pid: pid, started: started, token: token, signal: signal, output: output, report: result, language: p.language}
	p.own[pid] = c
	return c, nil
}

// WHY: 始まりの時刻が違う組は番号が使い回されているので、止めると関係の無いプロセスを壊す
func (p *processes) StopGroup(g domain.Group) (bool, error) {
	switch now, err := processStartedAt(g.Pgid()); {
	case err == nil && now != g.StartedAt(), err != nil && !processGroupLive(g.Pgid()):
		return false, nil
	case err != nil:
		return false, message.Errorf("子の組 %d の頭の始まりの時刻を読めないのに、組が残っている（止めずに残す）: %w",
			"Child process group %d remains but its leader's start time cannot be read (left running): %w", g.Pgid(), err)
	}
	for _, sig := range []syscall.Signal{syscall.SIGTERM, syscall.SIGKILL} {
		if err := syscall.Kill(-g.Pgid(), sig); err != nil && !errors.Is(err, syscall.ESRCH) {
			return false, message.Errorf("子の組に信号を送れない: %w", "Cannot signal the child process group: %w", err)
		}
		if p.gone(g) {
			break
		}
	}
	if c, own := p.own[g.Pgid()]; own && c.started == g.StartedAt() {
		c.reap()
		delete(p.own, g.Pgid())
	}
	if !p.gone(g) {
		return false, message.Errorf("子の組 %d が SIGKILL の後も残っている", "Child process group %d is still there after SIGKILL", g.Pgid())
	}
	return true, nil
}

// WHY: 頭だけを見ると、SIGTERM を無視する同じ組のプロセスが残ったまま、止めたと返す
func (p *processes) gone(g domain.Group) bool {
	for waited := time.Duration(0); waited < processStopWait; waited += processStopPoll {
		now, err := processStartedAt(g.Pgid())
		head := err != nil || now != g.StartedAt() || processZombie(g.Pgid())
		if head && !processGroupLive(g.Pgid()) {
			return true
		}
		if err := p.clock.Sleep(context.Background(), domain.Span(processStopPoll/time.Millisecond)); err != nil {
			return false
		}
	}
	return false
}

// WHY: ps を読めないときに居ないとみなすと、残った組を止めたと取り違える
func processGroupLive(pgid int) bool {
	cmd := exec.Command("ps", "-A", "-o", "pgid=,stat=")
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	out, err := cmd.Output()
	if err != nil {
		return true
	}
	for _, row := range strings.Split(string(out), "\n") {
		fields := strings.Fields(row)
		if len(fields) >= 2 && fields[0] == fmt.Sprint(pgid) && !strings.HasPrefix(fields[1], "Z") {
			return true
		}
	}
	return false
}

// WHY: ps の日付はロケールで変わるので、LC_ALL=C で読まないと記録した字と合わなくなる
func processStartedAt(pid int) (string, error) {
	return processPsField(pid, "lstart=")
}

//declscope:shared
func processZombie(pid int) bool {
	state, err := processPsField(pid, "stat=")
	return err == nil && strings.HasPrefix(state, "Z")
}

func processPsField(pid int, field string) (string, error) {
	cmd := exec.Command("ps", "-o", field, "-p", fmt.Sprint(pid))
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	out, err := cmd.Output()
	text := strings.TrimSpace(string(out))
	if text == "" {
		return "", message.Errorf("プロセス %d が見えない: %w", "Process %d is not visible: %w", pid, err)
	}
	return text, nil
}

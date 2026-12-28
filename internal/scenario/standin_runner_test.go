//go:build unix

//declscope:namespace standin

package scenario

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/step"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/stepfile"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

//declscope:shared
const standinLockedExit = 20

const standinPoll = 50 * time.Millisecond

type standinPlaces struct {
	root      string
	loop      string
	project   string
	worktrees string
}

func standinPlacesOf(root string) standinPlaces {
	return standinPlaces{root: root, loop: filepath.Join(root, "loop"), project: filepath.Join(root, "project"),
		worktrees: filepath.Join(root, "worktrees")}
}

//declscope:shared
func standinRunnerMain() int {
	p := standinPlacesOf(os.Getenv(standinRootEnv))
	lock, err := os.OpenFile(filepath.Join(p.loop, "runner.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		standinWarn(err)
		return 1
	}
	defer func() {
		_ = lock.Close() // WHY: 終われば OS がロックを外す
	}()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		standinSay("ほかのランナーが動いている")
		return standinLockedExit
	}
	if err := standinBoot(p); err != nil {
		standinWarn(err)
		return 1
	}
	for {
		done, idle, err := standinTurn(p)
		if err != nil {
			standinWarn(err)
			return 1
		}
		if done {
			return 0
		}
		if idle {
			time.Sleep(standinPoll)
		}
	}
}

func standinBoot(p standinPlaces) error {
	moved, err := standinSetAside(p.loop)
	if err != nil {
		return err
	}
	now := standinNow()
	var head []domain.Entry
	if moved > 0 {
		head = append(head, domain.NewEscalatedEntry(domain.NewStamp(now, 0, "", 0), domain.UnreadableLines, "", moved))
	}
	entries, err := standinEntries(p.loop)
	if err != nil {
		return err
	}
	f := standinFoldOf(entries)
	if !f.started {
		head = append(head, domain.NewLoopStartedEntry(now, "standin", "standin", 1))
	}
	head = append(head, domain.NewBootedEntry(now, os.Getenv(standinResumeEnv) == "true"))
	if err := exec.Command("gh", "auth", "status").Run(); err != nil && (!f.loopEscalated || os.Getenv(standinResumeEnv) == "true") {
		head = append(head, domain.NewEscalatedEntry(domain.NewStamp(now, 0, "", 0), domain.PreflightDenied, "", 0).
			WithNote("GitHub の認証が通らない。gh auth login で直してから再開する。トークンは使っていません"))
	}
	for _, l := range f.lanes {
		if l.open {
			standinStopGroup(entries, l.token)
			end := domain.NewReapedEntry(domain.NewStamp(now, l.issued.Round(), l.name, l.token), l.issued.Run(), domain.RunnerGone, false)
			head = append(head, end.WithUsage(domain.NewMissingUsage("ランナーが落ちて見ていない")).WithSeat(l.issued.Model(), l.issued.Seat()))
		}
	}
	return standinAppend(p.loop, head...)
}

// WHY: 始まりの時刻を照らさないと、OS が番号を使い回した別の組まで止める
func standinStopGroup(entries []domain.Entry, token int64) {
	for _, e := range entries {
		if e.Kind() == domain.Spawned && e.Token() == token && e.Group().Pgid() > 0 && worldPs(e.Group().Pgid(), "lstart=") == e.Group().StartedAt() {
			_ = syscall.Kill(-e.Group().Pgid(), syscall.SIGKILL) // WHY: もう居なければ ESRCH
		}
	}
}

func standinTurn(p standinPlaces) (done, idle bool, err error) {
	entries, err := standinEntries(p.loop)
	if err != nil {
		return false, false, err
	}
	if standinFoldOf(entries).halted {
		return true, false, nil
	}
	mainHead := ""
	if out, err := exec.Command("git", "-C", p.project, "ls-remote", "origin", "refs/heads/main").Output(); err == nil {
		mainHead = strings.Fields(string(out) + " ")[0]
	}
	t, ok := standinNext(entries, standinNow(), mainHead)
	if !ok {
		return false, true, nil
	}
	done, err = standinExecute(p, entries, t)
	return done, false, err
}

func standinExecute(p standinPlaces, entries []domain.Entry, t standinTicket) (bool, error) {
	now := standinNow()
	token := standinFoldOf(entries).maxToken + 1
	lease := standinLeaseMS(t.run.Step())
	cwd := p.project
	if t.branch != "" {
		cwd = filepath.Join(p.worktrees, t.run.Target().Theme())
	}
	stamp := domain.NewStamp(now, standinRound, t.lane, token)
	issued := domain.NewIssuedEntry(stamp, t.run, now+domain.Instant(lease)).WithSeat(t.model, t.seat).WithPlace(cwd, nil)
	if err := standinAppend(p.loop, issued); err != nil {
		return false, err
	}
	resultPath := filepath.Join(p.loop, "results", strconv.FormatInt(token, 10)+".json")
	order := stepfile.Order{Loop: p.loop, Project: p.project, Round: standinRound, Lane: t.lane, Token: token, Step: string(t.run.Step()),
		Theme: t.run.Target().Theme(), Slice: t.run.Target().Slice(), Attempt: t.run.Attempt(), Model: t.model, Seat: t.seat, Cwd: cwd,
		LeaseUntil: time.UnixMilli(int64(now) + lease).UTC(), ResultPath: resultPath}
	cmd, err := standinStartStep(p, order)
	if err != nil {
		return false, err
	}
	group := domain.NewGroup(cmd.Process.Pid, worldPs(cmd.Process.Pid, "lstart="))
	if err := standinAppend(p.loop, domain.NewSpawnedEntry(stamp, group)); err != nil {
		return false, err
	}
	reason, halted := standinWait(p, cmd, now+domain.Instant(lease))
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) // WHY: 包みの組に残った子（固まったエージェントなど）を残さない。もう居なければ ESRCH
	if reason != "" {
		end := domain.NewReapedEntry(domain.NewStamp(standinNow(), standinRound, t.lane, token), t.run, reason, false)
		return halted, standinAppend(p.loop, end.WithUsage(domain.NewMissingUsage("終わりを見ていない")).WithSeat(t.model, t.seat))
	}
	o := standinOutcome(resultPath, t.lane, token)
	lines, err := standinRecord(issued, o, standinNow())
	if err != nil {
		return false, err
	}
	if err := standinAppend(p.loop, lines...); err != nil {
		return false, err
	}
	return false, standinMaybeEscalate(p.loop, t.lane)
}

func standinLeaseMS(id domain.StepID) int64 {
	if ms, err := strconv.ParseInt(os.Getenv(standinLeaseEnv), 10, 64); err == nil && ms > 0 {
		return ms
	}
	for _, row := range step.Table() {
		if row.ID() == id {
			return int64(row.LeaseMinutes()) * int64(time.Minute/time.Millisecond)
		}
	}
	return int64(time.Minute / time.Millisecond)
}

func standinStartStep(p standinPlaces, order stepfile.Order) (*exec.Cmd, error) {
	raw, err := stepfile.EncodeOrder(order)
	if err != nil {
		return nil, fmt.Errorf("入力のファイルを作れない: %w", err)
	}
	orderPath := filepath.Join(p.loop, "orders", strconv.FormatInt(order.Token, 10)+".json")
	for _, dir := range []string{filepath.Dir(orderPath), filepath.Dir(order.ResultPath)} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, fmt.Errorf("フォルダを作れない: %w", err)
		}
	}
	if err := os.WriteFile(orderPath, raw, 0o600); err != nil {
		return nil, fmt.Errorf("入力のファイルを書けない: %w", err)
	}
	self, err := os.Executable()
	if err != nil {
		return nil, fmt.Errorf("自分の実行ファイルが分からない: %w", err)
	}
	cmd := exec.Command(self, "--order", orderPath)
	cmd.Env = append(os.Environ(), mainRoleEnv+"="+mainRoleStep)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("包みを起こせない: %w", err)
	}
	return cmd, nil
}

func standinWait(p standinPlaces, cmd *exec.Cmd, leaseUntil domain.Instant) (domain.Reason, bool) {
	for {
		var ws syscall.WaitStatus
		if got, err := syscall.Wait4(cmd.Process.Pid, &ws, syscall.WNOHANG, nil); err != nil || got == cmd.Process.Pid {
			return "", false
		}
		if standinNow() > leaseUntil {
			standinReap(cmd)
			return domain.LeaseExpired, false
		}
		if entries, err := standinEntries(p.loop); err == nil && standinFoldOf(entries).halted {
			standinReap(cmd)
			return domain.RunnerGone, true
		}
		time.Sleep(standinPoll)
	}
}

func standinReap(cmd *exec.Cmd) {
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) // WHY: もう居なければ ESRCH
	var ws syscall.WaitStatus
	_, _ = syscall.Wait4(cmd.Process.Pid, &ws, 0, nil) // WHY: 回収だけが要る
}

func standinOutcome(path, lane string, token int64) stepfile.Outcome {
	missing := stepfile.Outcome{Reason: string(domain.NoReply), UsageMissing: "結果のファイルが無い"}
	raw, err := os.ReadFile(path)
	if err != nil {
		return missing
	}
	o, err := stepfile.DecodeOutcome(raw)
	if err != nil || o.Lane != lane || o.Token != token {
		return missing
	}
	return o
}

func standinMaybeEscalate(loop, lane string) error {
	entries, err := standinEntries(loop)
	if err != nil {
		return err
	}
	f := standinFoldOf(entries)
	l := f.lane(lane)
	cause, ok := standinEscalation(l)
	if !ok {
		return nil
	}
	last := l.lastEnd
	return standinAppend(loop, domain.NewEscalatedEntry(domain.NewStamp(standinNow(), standinRound, lane, 0), cause, last.Reason(), 0))
}

//declscope:shared
func standinWarn(a ...any) {
	_, _ = fmt.Fprintln(os.Stderr, a...) // WHY: 標準エラーに書けなければ伝える先が無い
}

func standinSay(a ...any) {
	_, _ = fmt.Fprintln(os.Stdout, a...) // WHY: 標準出力に書けなければ伝える先が無い
}

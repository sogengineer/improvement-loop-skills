//declscope:namespace run

package runnercli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/hooks/shlex"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/oslock"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/recordfile"
	"github.com/sogengineer/improvement-loop-skills/internal/runner/application"
	runnerdomain "github.com/sogengineer/improvement-loop-skills/internal/runner/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/runner/infrastructure/binary"
	"github.com/sogengineer/improvement-loop-skills/internal/runner/infrastructure/launch"
	"github.com/sogengineer/improvement-loop-skills/internal/runner/infrastructure/notice"
	"github.com/sogengineer/improvement-loop-skills/internal/runner/infrastructure/occupancy"
	"github.com/sogengineer/improvement-loop-skills/internal/runner/infrastructure/preflight"
	"github.com/sogengineer/improvement-loop-skills/internal/runner/infrastructure/process"
	"github.com/sogengineer/improvement-loop-skills/internal/runner/infrastructure/runlog"
)

const runFormatWait = time.Minute

// WHY: 出し口は feature/ などしか push しないので、空打ちも同じ接頭辞のブランチで確かめる
const runPreflightBranch = "feature/loop-preflight-dry-run"

// WHY: Board はこの字で版の待ちを見分けるので、変えると理由の読めないエスカレーションになる
const runFormatBinaryMissing = "format_binary_missing"

func runSpan(d time.Duration) domain.Span {
	return domain.Span(d / time.Millisecond)
}

// WHY: 違う形の記録を読むと全部の行を寄せてしまうので、どのサブコマンドも読む前にここを通す
//
//declscope:shared
func runPinFormat(ctx context.Context, l loop, sub string, stdout, stderr io.Writer) (int, bool) {
	format, ok, err := recordfile.ReadRecordFormat(l.path)
	switch {
	case err != nil:
		return fail(stderr, l.engine.Language, err), true
	case !ok || format == recordfile.LineFormat:
		return 0, false
	}
	path := binary.FormatPath(runFormats(l), format)
	for {
		if _, err := os.Stat(path); err == nil {
			say(stderr, message.New("記録の形の版 %d はこの実行ファイル（版 %d）と違う。版の実行ファイル %s に入れ替わる",
				"The record format version %d differs from this executable (version %d). Switching to the versioned executable %s",
				format, recordfile.LineFormat, path).In(l.engine.Language))
			if err := binary.Exec(path, os.Args[1:], os.Environ()); err != nil {
				return fail(stderr, l.engine.Language, err), true
			}
		}
		wait := runFormatEscalation{Format: format, Binary: path, Since: *clockTime(l.clock.Now()), Reason: runFormatBinaryMissing}
		if sub != "run" {
			return runShowFormatWait(sub, wait, l.engine.Language, stdout, stderr), true
		}
		if err := runWriteFormatWait(l, wait); err != nil {
			say(stderr, message.FromError(err).In(l.engine.Language))
		}
		say(stderr, message.New("記録の形の版 %d の実行ファイル %s が無い。エスカレーションを1枚置いて待つ（置けば入れ替わる）",
			"No executable for record format version %d at %s. Leaving one escalation and waiting (put it there and it switches over)",
			format, path).In(l.engine.Language))
		if err := l.clock.Sleep(ctx, runSpan(runFormatWait)); err != nil {
			return exitOK, true
		}
	}
}

type runFormatEscalation struct {
	Format int       `json:"format"`
	Binary string    `json:"binary"`
	Since  time.Time `json:"since"`
	Reason string    `json:"reason"`
}

func runWriteFormatWait(l loop, wait runFormatEscalation) error {
	body, err := json.Marshal(wait)
	if err != nil {
		return message.Errorf("形の版の待ちを書けない: %w", "Cannot write the format version wait: %w", err)
	}
	if err := os.WriteFile(runFormatWaitPath(l), body, 0o600); err != nil {
		return message.Errorf("形の版の待ちを書けない: %w", "Cannot write the format version wait: %w", err)
	}
	return nil
}

func runShowFormatWait(sub string, wait runFormatEscalation, spoken message.Language, stdout, stderr io.Writer) int {
	if sub != "status" {
		say(stderr, message.New("記録の形の版 %d の実行ファイル %s が無いので、記録に書けない",
			"There is no executable for record format version %d at %s, so nothing can be written to the record",
			wait.Format, wait.Binary).In(spoken))
		return exitError
	}
	body, err := json.MarshalIndent(map[string]any{"format_escalation": wait}, "", "  ")
	if err != nil {
		return fail(stderr, spoken, err)
	}
	say(stdout, string(body))
	return exitOK
}

func runFormatWaitPath(l loop) string {
	return filepath.Join(l.dir, "format-escalation.json")
}

//declscope:shared
func runFormats(l loop) string {
	return filepath.Join(l.dir, "formats")
}

// WHY: 再開はロックの前に書く。後にすると、待っているランナーがロックを持つ間は記録できない
//
//declscope:shared
func run(ctx context.Context, o options, l loop, stderr io.Writer) int {
	if o.resume {
		if _, err := l.record.Append(domain.NewBootedEntry(l.clock.Now(), true)); err != nil {
			say(stderr, message.New("再開を記録できない: %v", "Cannot record the resume: %v", err).In(l.engine.Language))
			return exitError
		}
	}
	lock, err := oslock.TryLock(oslock.RunnerLock(filepath.Dir(l.dir)))
	if errors.Is(err, oslock.ErrLockHeld) {
		say(stderr, message.New("ランナーが動いている（ループのロックを持つプロセスがある）。このランナーは終わる",
			"A runner is already running (a process holds the loop lock). This runner exits").In(l.engine.Language))
		return exitLocked
	}
	if err != nil {
		return fail(stderr, l.engine.Language, err)
	}
	defer func() {
		_ = lock.Close() // WHY: 閉じられなくても、プロセスが終われば OS がロックを外す
	}()
	if err := launch.Keep(filepath.Dir(l.dir), o.limits.args()); err != nil {
		say(stderr, message.New("再開のときは上限の設定が既定に戻る: %v", "The limits go back to the defaults on resume: %v", err).In(l.engine.Language))
	}
	_ = os.Remove(runFormatWaitPath(l)) // WHY: 版が合って起きたので、前の待ちの1枚は要らない。無ければ何もしない
	runner, err := runAssemble(o, l, stderr)
	if err != nil {
		return fail(stderr, l.engine.Language, err)
	}
	if err := runner.Start(ctx, o.resume); err != nil {
		return fail(stderr, l.engine.Language, err)
	}
	return runLoops(ctx, runner, l.engine.Language, stderr)
}

func runLoops(ctx context.Context, runner *application.Runner, spoken message.Language, stderr io.Writer) int {
	stop, err := runner.Rounds(ctx)
	if err != nil {
		return fail(stderr, spoken, err)
	}
	if stop == application.RunnerDrained {
		return exitDrained
	}
	return exitOK
}

func runAssemble(o options, l loop, stderr io.Writer) (*application.Runner, error) {
	self, err := os.Executable()
	if err != nil {
		return nil, message.Errorf("自分の実行ファイルの場所を引けない: %w", "Cannot locate this executable: %w", err)
	}
	log := runlog.NewLog(filepath.Join(l.dir, "runner.log"), l.clock, stderr)
	if err := binary.KeepFormat(runFormats(l), self, recordfile.LineFormat); err != nil {
		log.Line(message.New("この形の版の実行ファイルを残せなかった。版を上げた後にこのループを終えられないかもしれない: %v",
			"Could not keep the executable for this format version. You may be unable to finish this loop after upgrading: %v",
			err).In(l.engine.Language))
	}
	watch, err := binary.NewWatch(self)
	if err != nil {
		return nil, err
	}
	ports, err := runPorts(l, self)
	if err != nil {
		return nil, err
	}
	ports.Record, ports.Occupancy, ports.Clock, ports.Log, ports.Binary = l.record, occupancy.NewOccupancy(), l.clock, log, watch
	log.Line(message.New("上限: 再スケジュールの合計 %s・実行中の時間の合計 %s・トークン %d・起こし直し %d 回/%s・同じ終了理由 %d 回/%s（0 は数えない）・"+
		"テーマの試行の合計 %d 回・リース 実装 %s・受け入れ %s・ほか %s（--lease %s があればそちら）",
		"Limits: total reschedule %s, total theme running time %s, tokens %d, restarts %d per %s, same termination reason %d per %s "+
			"(0 means not counted), total theme attempts %d, lease: implement %s, accept %s, others %s (--lease %s overrides them)",
		o.limits.rescheduleTime, o.limits.themeRunTime, o.limits.themeTokens, o.limits.restartLimit, o.limits.restartWindow,
		o.limits.escalationLimit, o.limits.escalationWindow, o.limits.themeTries, o.limits.leaseImplement,
		o.limits.leaseDrive, o.limits.leaseOther, o.lease).In(l.engine.Language))
	return application.NewRunner(ports, runLimits(o, l.engine)).WithPoll(runSpan(o.poll)), nil
}

// WHY: --lease は通しの筋書きが短くするための値なので、設定のリースより後に当てる
func runLimits(o options, g GoEngine) domain.Limits {
	limits := o.limits.limits()
	for id, lease := range g.Leases {
		// WHY: 設計は延ばすためだけの値なので、引数で長くした人の値を縮めない
		if lease > 0 && (id != domain.StepDesign || runSpan(lease) > limits.StepLease(id)) {
			limits = limits.WithStep(id, limits.StepTries(id), runSpan(lease))
		}
	}
	return limits.WithLease(runSpan(o.lease)).WithLanguage(g.Language)
}

func runPorts(l loop, self string) (application.RunnerPorts, error) {
	env := os.Environ()
	facts := preflight.Facts{ProjectDir: l.engine.Project, WorktreesDir: l.engine.Worktrees, PushBranch: runPreflightBranch, Language: l.engine.Language}
	words, err := shlex.Split(l.engine.Notice)
	if err != nil {
		return application.RunnerPorts{}, message.Errorf("harness.question-notify.command を語に分けられない: %w",
			"Cannot split harness.question-notify.command into words: %w", err)
	}
	spoken := l.engine.Language
	return application.RunnerPorts{Engine: l.engine.Engine, Language: spoken,
		Processes: process.NewProcesses(filepath.Join(l.dir, "lanes"), self, env, l.clock, spoken),
		Preflight: preflight.NewPreflight(facts, self, env), Notice: notice.New(words, filepath.Base(filepath.Dir(l.engine.Loop)), spoken),
		Slot: func(run domain.Run) (io.Closer, bool, error) { return runSlot(l, run) }}, nil
}

func runSlot(l loop, run domain.Run) (io.Closer, bool, error) {
	if !runnerdomain.LimitsHeavy(run, l.engine.Baseline) {
		return io.NopCloser(nil), true, nil
	}
	for i := 0; i < l.engine.CheckSlots; i++ {
		if f, err := oslock.TryLock(filepath.Join(l.dir, fmt.Sprintf("check-slot.%d.lock", i))); !errors.Is(err, oslock.ErrLockHeld) {
			return f, err == nil, err
		}
	}
	return nil, false, nil
}

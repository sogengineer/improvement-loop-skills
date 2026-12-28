//declscope:core

package runnercli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/record/application/record"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/recordfile"
	"github.com/sogengineer/improvement-loop-skills/internal/runner/application"
	runnerdomain "github.com/sogengineer/improvement-loop-skills/internal/runner/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/runner/infrastructure/clock"
	"github.com/sogengineer/improvement-loop-skills/internal/runner/infrastructure/launch"
)

// WHY: 75 は版の上げの切れ目で自分を終えた印。OS（launchd の KeepAlive の SuccessfulExit=false）は 0 でない終わりだけを起こし直す
//
//declscope:shared
const (
	exitOK      = 0
	exitError   = 1
	exitLocked  = 20
	exitDrained = 75
)

const exitUsage = 2

const usageHead = "使い方: loopctl runner --config <config.yaml> [--resume] [--poll <間>] [--lease <長さ>] [上限の設定]" +
	"｜loopctl runner instruct --config <config.yaml> [--lane <レーン>] [--text <人の決定。retry の後の依頼文に載る>] <retry|abandon|halt>" +
	"｜loopctl runner status --config <config.yaml>" +
	"｜loopctl runner resume --config <config.yaml>" +
	"｜loopctl runner service <plist|install|uninstall> --config <config.yaml> [--bin <loopctl>] [上限の設定]"

// WHY: 上限の設定の一覧と既定の値は、登録した引数から作る。手で書くと、既定を変えたり引数を足したりしたときに使い方の文が古くなる
func usage() string {
	flags := flag.NewFlagSet("runner", flag.ContinueOnError)
	var f limitFlags
	f.register(flags)
	var parts []string
	flags.VisitAll(func(fl *flag.Flag) { parts = append(parts, "--"+fl.Name+" "+fl.DefValue) })
	return usageHead + "。上限の設定（既定の値。0 は数えない）: " + strings.Join(parts, " ")
}

//declscope:shared
type options struct {
	config string
	resume bool
	//declscope:private
	lane, text string
	poll       time.Duration
	lease      time.Duration
	bin        string
	rest       []string
	limits     limitFlags
}

type GoEngine struct {
	Loop       string
	Engine     application.EnginePort
	Project    string
	Worktrees  string
	Leases     map[domain.StepID]time.Duration
	Notice     string
	CheckSlots int
	Baseline   bool
}

type EngineChoice func(config string) (GoEngine, bool, error)

func Main(args []string, stdout, stderr io.Writer, choose EngineChoice) int {
	sub, opts, err := mainArgs(args)
	if err != nil {
		say(stderr, err.Error()+"\n"+usage())
		return exitUsage
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	l, err := open(opts, choose)
	if err != nil {
		return fail(stderr, err)
	}
	if sub == "service" {
		return service(opts, l, stdout, stderr)
	}
	if code, done := runPinFormat(ctx, l, sub, stdout, stderr); done {
		return code
	}
	switch sub {
	case "instruct":
		return instruct(opts, l, stderr)
	case "status":
		return status(l, stdout, stderr)
	case "resume":
		sleep := func(d time.Duration) error { return l.clock.Sleep(ctx, limitSpan(d)) }
		return resume(l, sleep, func() error { return resumeStart(opts, l, launch.Detach) }, stderr)
	}
	return run(ctx, opts, l, stderr)
}

func mainArgs(args []string) (string, options, error) {
	sub := "run"
	if len(args) > 0 && slices.Contains([]string{"instruct", "status", "service", "resume"}, args[0]) {
		sub, args = args[0], args[1:]
	}
	if sub == "service" && len(args) > 0 {
		args = append(append([]string(nil), args[1:]...), args[0]) // WHY: 動き（plist・install・uninstall）を先に書いても、引数の読み手が後ろの設定を読めるよう末尾へ回す
	}
	opts, err := parse(args)
	switch {
	case err != nil:
	case sub == "run" && len(opts.rest) > 0:
		err = fmt.Errorf("loopctl runner に %s は無い", opts.rest[0])
	case sub == "instruct":
		_, _, err = instruction(opts)
	case sub == "service":
		err = serviceAction(opts)
	}
	return sub, opts, err
}

// WHY: 別の読み方で決めると、--help や打ち間違いでも、ほかの値に書いた設定のループでも始まってしまう
func Runs(args []string) (config string, runs, foreground bool) {
	sub, opts, err := mainArgs(args)
	foreground = err == nil && sub == "run"
	return opts.config, foreground || err == nil && sub == "service" && opts.rest[0] == "install", foreground
}

//declscope:shared
type limitFlags struct {
	rescheduleTime   time.Duration
	themeRunTime     time.Duration
	themeTokens      int64
	restartWindow    time.Duration
	restartLimit     int
	escalationWindow time.Duration
	escalationLimit  int
	themeTries       int
	leaseImplement   time.Duration
	leaseDrive       time.Duration
	leaseOther       time.Duration
}

//declscope:shared
func (f *limitFlags) register(flags *flag.FlagSet) {
	density := domain.DefaultDensity()
	window := time.Duration(density.Window()) * time.Millisecond
	flags.DurationVar(&f.rescheduleTime, "reschedule-time", time.Duration(domain.RescheduleTimeLimit())*time.Millisecond, "1つのステップの再スケジュールの合計の時間")
	flags.DurationVar(&f.themeRunTime, "theme-run-time", time.Duration(domain.ThemeRunTimeLimit())*time.Millisecond, "テーマの実行中の時間の合計（0 は数えない）")
	flags.Int64Var(&f.themeTokens, "theme-tokens", domain.ThemeTokenLimit(), "テーマのトークンの合計（0 は数えない）")
	flags.DurationVar(&f.restartWindow, "restart-window", window, "ランナー自身の起こし直しを数える窓")
	flags.IntVar(&f.restartLimit, "restart-limit", density.Limit(), "窓の中の起こし直しの上限（0 は数えない）")
	flags.DurationVar(&f.escalationWindow, "escalation-window", window, "同じ終了理由のエスカレーションを数える窓")
	flags.IntVar(&f.escalationLimit, "escalation-limit", density.Limit(), "窓の中の同じ終了理由のエスカレーションの上限（0 は数えない）")
	base := runnerdomain.TableLimits()
	flags.IntVar(&f.themeTries, "theme-tries", base.ThemeTries(), "テーマの試行の合計の上限")
	for _, l := range []struct {
		to   *time.Duration
		name string
		step domain.StepID
		what string
	}{
		{&f.leaseImplement, "lease-implement", domain.StepImplement, "実装（直しを含む）"},
		{&f.leaseDrive, "lease-drive", domain.StepAccept, "受け入れ（動かして確かめる）"},
		{&f.leaseOther, "lease-other", domain.StepDesign, "ほかのエージェント（取り込み・設計・レビュー・ふりかえり）"},
	} {
		flags.DurationVar(l.to, l.name, time.Duration(base.StepLease(l.step))*time.Millisecond, l.what+"のステップの1回の試行の時間の上限（--lease があればそちら）")
	}
	flags.Duration("lease-fix", 0, "使わない（直しはステップの表の実装の行で走り、--lease-implement が効く）。前に OS に登録した起動の引数を通すためだけに受ける")
	flags.Duration("record-wait", 0, "使わない（エンジンは同じプロセスで、ロックの待ちが無い）。前に OS に登録した起動の引数を通すためだけに受ける")
}

//declscope:shared
func (f limitFlags) args() []string {
	return []string{
		"--reschedule-time", f.rescheduleTime.String(), "--theme-run-time", f.themeRunTime.String(), "--theme-tokens", fmt.Sprint(f.themeTokens),
		"--restart-window", f.restartWindow.String(), "--restart-limit", fmt.Sprint(f.restartLimit),
		"--escalation-window", f.escalationWindow.String(), "--escalation-limit", fmt.Sprint(f.escalationLimit),
		"--theme-tries", fmt.Sprint(f.themeTries), "--lease-implement", f.leaseImplement.String(),
		"--lease-drive", f.leaseDrive.String(), "--lease-other", f.leaseOther.String(),
	}
}

//declscope:shared
func (f limitFlags) limits() domain.Limits {
	limits := runnerdomain.TableLimits().
		WithTotals(limitSpan(f.rescheduleTime), limitSpan(f.themeRunTime), f.themeTokens).
		WithDensity(domain.NewDensity(limitSpan(f.restartWindow), f.restartLimit), domain.NewDensity(limitSpan(f.escalationWindow), f.escalationLimit)).
		WithThemeTries(f.themeTries)
	leases := map[domain.StepID]time.Duration{domain.StepImplement: f.leaseImplement, domain.StepAccept: f.leaseDrive}
	for _, id := range []domain.StepID{domain.StepIntake, domain.StepDesign, domain.StepReview, domain.StepRetro} {
		leases[id] = f.leaseOther
	}
	for id, lease := range leases {
		if lease > 0 {
			limits = limits.WithStep(id, limits.StepTries(id), limitSpan(lease))
		}
	}
	return limits
}

func limitSpan(d time.Duration) domain.Span {
	return domain.Span(d / time.Millisecond)
}

//declscope:shared(test)
func parse(args []string) (options, error) {
	var o options
	flags := flag.NewFlagSet("runner", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&o.config, "config", "", "config.yaml の絶対パス")
	flags.String("engine", "", "使わない（エンジンは同じプロセスの Go のエンジン）。前に OS に登録した起動の引数を通すためだけに受ける")
	flags.String("python", "", "使わない（Python のエンジンを起こさない）。前に OS に登録した起動の引数を通すためだけに受ける")
	flags.BoolVar(&o.resume, "resume", false, "ループを止めた後に、人が起こし直す")
	flags.StringVar(&o.lane, "lane", "", "指示を当てるレーン（retry・abandon）")
	flags.StringVar(&o.text, "text", "", "指示に添える人の決定。記録に残し、retry の後の依頼文に必ず載せる")
	flags.DurationVar(&o.poll, "poll", 0, "回りの間の待ち（通しの筋書きが短くする。既定は2秒）")
	flags.DurationVar(&o.lease, "lease", 0, "1回の試行の時間の上限（通しの筋書きが短くする。既定はステップごとの値）")
	flags.StringVar(&o.bin, "bin", "", "OS に登録する実行ファイル（既定は自分。版つきでない場所）")
	o.limits.register(flags)
	if err := flags.Parse(args); err != nil {
		return o, fmt.Errorf("引数を読めない: %w", err)
	}
	if o.config == "" {
		return o, errors.New("--config が要る")
	}
	o.rest = flags.Args()
	return o, nil
}

//declscope:shared
type loop struct {
	dir    string
	path   string
	record record.RecordPort
	clock  application.Clock
	engine GoEngine
}

var errNoLoop = errors.New("まだ始めていないループ。loopctl runner で始める")

func open(o options, choose EngineChoice) (loop, error) {
	g, ok, err := choose(o.config)
	switch {
	case err != nil:
		return loop{}, fmt.Errorf("ループの設定を読めない: %w", err)
	case !ok:
		return loop{}, errNoLoop
	}
	l, err := openLoop(g.Loop, clock.NewClock())
	l.engine = g
	return l, err
}

//declscope:shared(test)
func openLoop(harness string, clk application.Clock) (loop, error) {
	dir := filepath.Join(harness, "go-runner")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return loop{}, fmt.Errorf("ランナーのフォルダを作れない: %w", err)
	}
	path := filepath.Join(harness, "go-runner.jsonl")
	return loop{dir: dir, path: path, record: recordfile.NewRecordFile(path, clk.Now, snapshot(dir)), clock: clk}, nil
}

func instruct(o options, l loop, stderr io.Writer) int {
	what, lane, err := instruction(o)
	if err != nil {
		say(stderr, err.Error())
		return exitUsage
	}
	rec, err := l.record.Load()
	if err != nil {
		return fail(stderr, err)
	}
	if _, err := l.record.Append(domain.NewInstructionEntry(domain.NewStamp(l.clock.Now(), rec.Lane(lane).Round(), lane, 0), what).WithNote(o.text)); err != nil {
		return fail(stderr, err)
	}
	return exitOK
}

func instruction(o options) (domain.Instruction, string, error) {
	if len(o.rest) != 1 {
		return "", "", errors.New("指示を1つ書く")
	}
	what := domain.Instruction(o.rest[0])
	if !slices.Contains(domain.Instructions(), what) {
		return "", "", errors.New("指示は retry・abandon・halt の3つ（再開は loopctl runner --resume で起こし直す）")
	}
	if what == domain.Halt {
		return what, "", nil
	}
	if o.lane == "" {
		return "", "", errors.New("retry・abandon には --lane が要る")
	}
	return what, o.lane, nil
}

//declscope:shared
func clockTime(i domain.Instant) *time.Time {
	if i.IsZero() {
		return nil
	}
	t := time.UnixMilli(int64(i)).UTC()
	return &t
}

//declscope:shared
func say(w io.Writer, text string) {
	_, _ = fmt.Fprintln(w, text) // WHY: 書けないときは知らせる先が無く、終了コードで伝える
}

//declscope:shared
func fail(w io.Writer, err error) int {
	say(w, err.Error())
	return exitError
}

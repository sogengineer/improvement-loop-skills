//declscope:core

package runnercli

import (
	"context"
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

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/infrastructure/locale"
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

// WHY: 上限の設定の一覧と既定の値は、登録した引数から作る。手で書くと、既定を変えたり引数を足したりしたときに使い方の文が古くなる
func usage() message.Text {
	flags := flag.NewFlagSet("runner", flag.ContinueOnError)
	var f limitFlags
	f.register(flags)
	var parts []string
	flags.VisitAll(func(fl *flag.Flag) { parts = append(parts, "--"+fl.Name+" "+fl.DefValue) })
	return message.New("使い方: loopctl runner --config <config.yaml> [--resume] [--poll <間>] [--lease <長さ>] [上限の設定]"+
		"｜loopctl runner instruct --config <config.yaml> [--lane <レーン>] [--text <人の決定。retry の後の依頼文に載る>] <retry|abandon|halt>"+
		"｜loopctl runner status --config <config.yaml>"+
		"｜loopctl runner resume --config <config.yaml>"+
		"｜loopctl runner service <plist|install|uninstall> --config <config.yaml> [--bin <loopctl>] [上限の設定]"+
		"。上限の設定（既定の値。0 は数えない）: %s",
		"Usage: loopctl runner --config <config.yaml> [--resume] [--poll <interval>] [--lease <duration>] [limits]"+
			" | loopctl runner instruct --config <config.yaml> [--lane <lane>] [--text <a person's decision, added to the prompt after retry>] <retry|abandon|halt>"+
			" | loopctl runner status --config <config.yaml>"+
			" | loopctl runner resume --config <config.yaml>"+
			" | loopctl runner service <plist|install|uninstall> --config <config.yaml> [--bin <loopctl>] [limits]"+
			". Limits (defaults; 0 means not counted): %s", strings.Join(parts, " "))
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
	Language   message.Language
}

type EngineChoice func(config string) (GoEngine, bool, error)

func Main(args []string, stdout, stderr io.Writer, choose EngineChoice) int {
	sub, opts, err := mainArgs(args)
	if err != nil {
		machine := locale.Detect()
		say(stderr, message.FromError(err).In(machine)+"\n"+usage().In(machine))
		return exitUsage
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	l, err := open(opts, choose)
	if err != nil {
		spoken := l.engine.Language
		if spoken == "" {
			spoken = locale.Detect()
		}
		return fail(stderr, spoken, err)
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
	case sub == "instruct":
		_, _, err = instruction(opts)
	case sub == "service":
		err = serviceAction(opts)
	case len(opts.rest) > 0:
		err = message.Errorf("loopctl runner に %s は無い", "loopctl runner has no %s", opts.rest[0])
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
	flags.DurationVar(&f.rescheduleTime, "reschedule-time", time.Duration(domain.RescheduleTimeLimit())*time.Millisecond, "")
	flags.DurationVar(&f.themeRunTime, "theme-run-time", time.Duration(domain.ThemeRunTimeLimit())*time.Millisecond, "")
	flags.Int64Var(&f.themeTokens, "theme-tokens", domain.ThemeTokenLimit(), "")
	flags.DurationVar(&f.restartWindow, "restart-window", window, "")
	flags.IntVar(&f.restartLimit, "restart-limit", density.Limit(), "")
	flags.DurationVar(&f.escalationWindow, "escalation-window", window, "")
	flags.IntVar(&f.escalationLimit, "escalation-limit", density.Limit(), "")
	base := runnerdomain.TableLimits()
	flags.IntVar(&f.themeTries, "theme-tries", base.ThemeTries(), "")
	for _, l := range []struct {
		to   *time.Duration
		name string
		step domain.StepID
	}{
		{&f.leaseImplement, "lease-implement", domain.StepImplement},
		{&f.leaseDrive, "lease-drive", domain.StepAccept},
		{&f.leaseOther, "lease-other", domain.StepDesign},
	} {
		flags.DurationVar(l.to, l.name, time.Duration(base.StepLease(l.step))*time.Millisecond, "")
	}
	// WHY: 前に OS に登録した起動の引数に残るので、受けないと起こし直しが引数の誤りで落ちる
	flags.Duration("lease-fix", 0, "")
	flags.Duration("record-wait", 0, "")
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
	flags.StringVar(&o.config, "config", "", "")
	// WHY: 前に OS に登録した起動の引数に残るので、受けないと起こし直しが引数の誤りで落ちる
	flags.String("engine", "", "")
	flags.String("python", "", "")
	flags.BoolVar(&o.resume, "resume", false, "")
	flags.StringVar(&o.lane, "lane", "", "")
	flags.StringVar(&o.text, "text", "", "")
	flags.DurationVar(&o.poll, "poll", 0, "")
	flags.DurationVar(&o.lease, "lease", 0, "")
	flags.StringVar(&o.bin, "bin", "", "")
	o.limits.register(flags)
	if err := flags.Parse(args); err != nil {
		return o, message.Errorf("引数を読めない: %w", "Cannot read the arguments: %w", err)
	}
	if o.config == "" {
		return o, message.Errorf("--config が要る", "--config is required")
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

var errNoLoop = message.Errorf("まだ始めていないループ。loopctl runner で始める", "The loop has not started yet. Start it with loopctl runner")

func open(o options, choose EngineChoice) (loop, error) {
	g, ok, err := choose(o.config)
	switch {
	case err != nil:
		return loop{engine: g}, message.Errorf("ループの設定を読めない: %w", "Cannot read the loop settings: %w", err)
	case !ok:
		return loop{engine: g}, errNoLoop
	}
	l, err := openLoop(g.Loop, clock.NewClock())
	l.engine = g
	return l, err
}

//declscope:shared(test)
func openLoop(harness string, clk application.Clock) (loop, error) {
	dir := filepath.Join(harness, "go-runner")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return loop{}, message.Errorf("ランナーのフォルダを作れない: %w", "Cannot create the runner folder: %w", err)
	}
	path := filepath.Join(harness, "go-runner.jsonl")
	return loop{dir: dir, path: path, record: recordfile.NewRecordFile(path, clk.Now, snapshot(dir)), clock: clk}, nil
}

func instruct(o options, l loop, stderr io.Writer) int {
	what, lane, err := instruction(o)
	if err != nil {
		say(stderr, message.FromError(err).In(l.engine.Language))
		return exitUsage
	}
	rec, err := l.record.Load()
	if err != nil {
		return fail(stderr, l.engine.Language, err)
	}
	if _, err := l.record.Append(domain.NewInstructionEntry(domain.NewStamp(l.clock.Now(), rec.Lane(lane).Round(), lane, 0), what).WithNote(o.text)); err != nil {
		return fail(stderr, l.engine.Language, err)
	}
	return exitOK
}

func instruction(o options) (domain.Instruction, string, error) {
	if len(o.rest) != 1 {
		return "", "", message.Errorf("指示を1つ書く", "Give one instruction")
	}
	what := domain.Instruction(o.rest[0])
	if !slices.Contains(domain.Instructions(), what) {
		return "", "", message.Errorf("指示は retry・abandon・halt の3つ（再開は loopctl runner --resume で起こし直す）",
			"The instructions are retry, abandon and halt (to resume, restart with loopctl runner --resume)")
	}
	if what == domain.Halt {
		return what, "", nil
	}
	if o.lane == "" {
		return "", "", message.Errorf("retry・abandon には --lane が要る", "retry and abandon need --lane")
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
func fail(w io.Writer, l message.Language, err error) int {
	say(w, message.FromError(err).In(l))
	return exitError
}

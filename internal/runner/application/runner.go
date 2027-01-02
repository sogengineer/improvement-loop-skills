package application

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/application/record"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	runnerdomain "github.com/sogengineer/improvement-loop-skills/internal/runner/domain"
)

const runnerPoll = domain.Minute / 30

type RunnerPorts struct {
	Record    record.RecordPort
	Engine    EnginePort
	Processes ProcessPort
	Occupancy OccupancyPort
	Clock     Clock
	Log       LogPort
	Binary    BinaryPort
	Preflight PreflightPort
	Notice    NoticePort
	Slot      func(run domain.Run) (slot io.Closer, free bool, err error)
	Language  message.Language
}

func (r *Runner) say(text message.Text) {
	r.ports.Log.Line(text.In(r.ports.Language))
}

type RunnerStop string

const (
	RunnerKeepGoing RunnerStop = ""
	RunnerHalted    RunnerStop = "halted"
	RunnerDrained   RunnerStop = "drained"
)

// WHY: このメモリは排他していないので、回りの流れ1本の外から触ると競合する
type Runner struct {
	ports     RunnerPorts
	limits    domain.Limits
	poll      domain.Span
	mine      map[string]Child
	results   map[string]string
	quiet     bool
	downSince domain.Instant
	downWhy   string
	stalled   string
	waiting   map[string]bool
	checked   bool
}

func NewRunner(ports RunnerPorts, limits domain.Limits) *Runner {
	return &Runner{ports: ports, limits: limits, poll: runnerPoll, mine: map[string]Child{}, results: map[string]string{}, waiting: map[string]bool{}, quiet: true}
}

func (r *Runner) WithPoll(poll domain.Span) *Runner {
	if poll > 0 {
		r.poll = poll
	}
	return r
}

// WHY: 再開の起動の行はロックの前に書いてあるので、ここでも書くと同じ起動を2度数える
func (r *Runner) Start(_ context.Context, resumed bool) error {
	now := r.ports.Clock.Now()
	load := func() (domain.Record, error) { return r.append(domain.NewBootedEntry(now, false)) }
	if resumed {
		load = r.ports.Record.Load
	}
	rec, err := load()
	if err != nil {
		return err
	}
	if rec.Stall() == "" && rec.RestartBurst(now, r.limits.Restarts()) {
		r.say(message.New("ランナーの起こし直しが窓の中で上限を超えた。起こし直しをやめ、人の再開を待つ",
			"The runner restarted more often than the limit within the window. It stops restarting and waits for a person to resume"))
		if _, err := r.appendKeep(rec, domain.NewEscalatedEntry(runnerLoop(now), domain.RestartBurst, "", 0)); err != nil {
			return err
		}
	}
	return nil
}

func (r *Runner) Rounds(ctx context.Context) (RunnerStop, error) {
	for {
		stop, err := r.Round(ctx)
		if err != nil || stop != RunnerKeepGoing {
			return stop, err
		}
		if err := r.ports.Clock.Sleep(ctx, r.poll); err != nil {
			return RunnerKeepGoing, nil
		}
	}
}

func (r *Runner) Round(ctx context.Context) (RunnerStop, error) {
	rec, err := r.ports.Record.Load()
	if err != nil {
		return RunnerKeepGoing, message.Errorf("ランナーの記録を読めない: %w", "The runner cannot read the record: %w", err)
	}
	if rec.BootStall() {
		r.quiet = true
		r.noteStall(rec)
		return RunnerKeepGoing, nil
	}
	for _, name := range rec.Names() {
		if rec, err = r.watch(ctx, rec, rec.Lane(name)); err != nil {
			return RunnerKeepGoing, err
		}
	}
	draining := r.ports.Binary != nil && r.ports.Binary.Replaced()
	if rec, err = r.gate(ctx, rec, draining); err != nil {
		return RunnerKeepGoing, err
	}
	switch {
	case rec.Halted() && !runnerAnyOpen(rec):
		return RunnerHalted, nil
	case draining && !runnerAnyOpen(rec):
		r.say(message.New("実行ファイルが置き換わった。開いている番号が無いので終わり、新しい実行ファイルで起こし直してもらう",
			"The executable was replaced. No fencing token is open, so the runner exits to be restarted with the new executable"))
		return RunnerDrained, nil
	case rec.Halted() || draining:
		return RunnerKeepGoing, nil
	}
	return r.engineRound(ctx, rec)
}

func (r *Runner) down(now domain.Instant, why string) {
	if r.downSince == 0 {
		r.downSince = now
	}
	r.downWhy = why
}

// WHY: 専用の訳を足すと記録の形が変わるので、時間の上限の訳を使い、作れない理由は文に書く
func (r *Runner) silence(rec domain.Record) error {
	since, why := r.downSince, r.downWhy
	now := r.ports.Clock.Now()
	if since == 0 || rec.Stall() != "" || rec.Halted() || now.Since(since) < r.limits.EngineSilence() {
		return nil
	}
	note := message.New("エンジン（loopctl）の%s。%d 分のあいだ続いたので、新しく起こさずに知らせます。エンジンの設定と記録を確かめてから、ループを再開してください。",
		"Engine (loopctl): %s. This went on for %d minutes, so nothing new is launched and you are told instead. "+
			"Check the engine settings and the record, then resume the loop.",
		strings.TrimSuffix(why, "。"), now.Since(since)/domain.Minute).In(r.ports.Language)
	r.ports.Log.Line(note)
	_, err := r.appendKeep(rec, domain.NewEscalatedEntry(runnerLoop(now), domain.RunTimeLimit, "", 0).WithNote(note))
	return err
}

// WHY: 止まっていた間の時刻を残すと、再開した直後に、券を作れないのが長く続いたと判定される
func (r *Runner) gate(ctx context.Context, rec domain.Record, draining bool) (domain.Record, error) {
	if rec.Stall() == domain.PreflightDenied {
		r.checked = false
	}
	var err error
	if !rec.Halted() && rec.Stall() == "" && !draining && !r.checked {
		rec, err = r.preflight(ctx, rec)
	}
	quiet := rec.Halted() || rec.Stall() != "" || draining || !r.checked
	if r.quiet && !quiet {
		r.downSince = 0
	}
	r.quiet = quiet
	r.noteStall(rec)
	return rec, err
}

func (r *Runner) preflight(ctx context.Context, rec domain.Record) (domain.Record, error) {
	ops := runnerdomain.PreflightOperations(rec.DeniedOperations())
	var failures []runnerdomain.PreflightFailure
	guards := runnerdomain.NewPreflightOperation(runnerdomain.PreflightGuards)
	labels := make([]message.Text, 0, len(ops)+1)
	labels = append(labels, guards.Label())
	failed := func(op runnerdomain.PreflightOperation, err error) {
		failures = append(failures, runnerdomain.NewPreflightFailure(op, message.FromError(err).In(r.ports.Language)))
	}
	if err := r.ports.Engine.InstallGuards(ctx); err != nil {
		failed(guards, err)
	}
	for _, op := range ops {
		labels = append(labels, op.Label())
		if err := r.ports.Preflight.Try(ctx, op); err != nil {
			failed(op, err)
		}
	}
	r.say(message.New("事前点検で空打ちした: %s", "Preflight check tried: %s", runnerdomain.PreflightList(labels)))
	if len(failures) == 0 {
		r.checked = true
		return rec, nil
	}
	note := runnerdomain.PreflightNote(failures).In(r.ports.Language)
	r.ports.Log.Line(note)
	return r.appendKeep(rec, domain.NewEscalatedEntry(runnerLoop(r.ports.Clock.Now()), domain.PreflightDenied, "", 0).WithNote(note))
}

// WHY: 訳はランナー自身の起こし直しと同じなので、続いた終了理由を持たせて見分ける
func (r *Runner) burst(rec domain.Record) error {
	now := r.ports.Clock.Now()
	reason, hit := rec.EscalationBurst(now, r.limits.Escalations())
	if rec.Stall() != "" || !hit {
		return nil
	}
	r.say(message.New("同じ終了理由（%s）のエスカレーションが窓の中で上限を超えた。新しく起こさず、人の再開を待つ",
		"Escalations with the same termination reason (%s) exceeded the limit within the window. Nothing new is launched until a person resumes", reason))
	_, err := r.appendKeep(rec, domain.NewEscalatedEntry(runnerLoop(now), domain.RestartBurst, reason, 0))
	return err
}

func (r *Runner) noteStall(rec domain.Record) {
	stalled := strings.TrimSuffix(string(rec.Stall())+" "+string(rec.StallReason()), " ")
	if stalled != r.stalled {
		r.stalled = stalled
		if r.stalled != "" {
			r.say(message.New("ループ全体のエスカレーション（%s）。loopctl runner --resume で再開する",
				"Loop-wide escalation (%s). Resume with loopctl runner --resume", r.stalled))
		}
	}
}

// WHY: リースより先に終了を見る。逆にすると、時間切れの後に書いた返答を読まずに捨てる
func (r *Runner) watch(ctx context.Context, rec domain.Record, lane domain.Lane) (domain.Record, error) {
	if !lane.Open() {
		return rec, nil
	}
	child, mine := r.mine[lane.Name()]
	if rec.Halted() || !mine || child.Token() != lane.Token() {
		return r.reap(rec, lane, domain.RunnerGone)
	}
	if end, ended := child.Ended(); ended {
		return r.engineFinish(ctx, rec, lane, end.Tail)
	}
	if lane.LeaseExpired(r.ports.Clock.Now()) {
		return r.reap(rec, lane, domain.LeaseExpired)
	}
	return rec, nil
}

// WHY: モデルの無いトークンの行は読まれないので、モデル名が無ければ取れない訳にする
func runnerUsage(lane domain.Lane, usage domain.Usage, l message.Language) domain.Usage {
	switch {
	case usage.Missing() != "":
		return usage
	case lane.Model() == "":
		return domain.NewMissingUsage(message.New("起こしたモデルの名が分からない", "The name of the launched model is unknown").In(l))
	}
	return usage
}

func (r *Runner) forget(lane domain.Lane) {
	delete(r.mine, lane.Name())
	delete(r.results, lane.Name())
}

// WHY: worktree の無いステップは居残りを聞けないので、組が止まったと確かめられなければ居残りとする
func (r *Runner) reap(rec domain.Record, lane domain.Lane, reason domain.Reason) (domain.Record, error) {
	group := lane.Group()
	child, mine := r.mine[lane.Name()]
	if mine && group.Pgid() == 0 {
		group = child.Group()
	}
	var unstopped error
	if group.Pgid() != 0 {
		_, unstopped = r.ports.Processes.StopGroup(group)
	}
	usage := domain.NewMissingUsage(message.New("子の出力を読む前に止めた", "Stopped before the child process output was read").In(r.ports.Language))
	if mine {
		if end, ended := child.Ended(); ended {
			usage = runnerUsage(lane, end.Usage, r.ports.Language)
		}
	}
	stay, err := r.ports.Occupancy.Occupants(lane.Dirs())
	occupied := unstopped != nil || err != nil || len(stay) > 0
	if occupied {
		r.say(message.New("worktree に居残りがある・確かめられない・子の組が止まったか確かめられない: %s %s %v %v",
			"Processes are left in the worktree, or that or the stop of the child process group cannot be confirmed: %s %s %v %v",
			lane.Name(), strings.Join(stay, message.New("、", ", ").In(r.ports.Language)), err, unstopped))
	}
	stamp := domain.NewStamp(r.ports.Clock.Now(), lane.Round(), lane.Name(), lane.Token())
	end := domain.NewReapedEntry(stamp, lane.Run(), reason, occupied).WithSeat(lane.Model(), "").WithUsage(usage)
	next, err := r.append(r.ports.Engine.HandOver(end, lane.Seat()))
	r.forget(lane)
	return runnerKeep(rec, next, err)
}

func (r *Runner) appendKeep(rec domain.Record, e domain.Entry) (domain.Record, error) {
	next, err := r.append(e)
	return runnerKeep(rec, next, err)
}

func (r *Runner) append(e domain.Entry) (domain.Record, error) {
	next, err := r.ports.Record.Append(e)
	if err != nil {
		return next, message.Errorf("ランナーの記録に書けない（%s %s）: %w", "The runner cannot write to the record (%s %s): %w", e.Kind(), e.Lane(), err)
	}
	r.notify(e)
	return next, nil
}

func runnerLoop(now domain.Instant) domain.Stamp {
	return domain.NewStamp(now, 0, "", 0)
}

func runnerLane(lane domain.Lane, now domain.Instant) domain.Stamp {
	return domain.NewStamp(now, lane.Round(), lane.Name(), 0)
}

// WHY: 人の指示が同じ時に記録へ入り、行が受け付けられないことがある。そのときは前の記録のまま次の回りで決め直し、ほかの誤りは返す
func runnerKeep(rec, next domain.Record, err error) (domain.Record, error) {
	var refused *domain.RefusedError
	switch {
	case err == nil:
		return next, nil
	case errors.As(err, &refused):
		return rec, nil
	}
	return rec, err
}

func runnerAnyOpen(rec domain.Record) bool {
	return slices.ContainsFunc(rec.Names(), func(name string) bool { return rec.Lane(name).Open() })
}

//declscope:namespace runner

package application

import (
	"context"
	"io"
	"slices"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/engine"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

// WHY: 終わったランナーを 0 でない終了コードで返すと、launchd が起こし直し続ける
const RunnerFinished RunnerStop = "finished"

func RunnerLoopFinished(entries []domain.Entry) bool {
	return engine.Finished(entries)
}

// WHY: ランナーの interface はエンジンを参照できない（層の検査）
func RunnerNote(note string, l message.Language) string {
	return engine.NoteIn(note, l)
}

func (r *Runner) engineRound(ctx context.Context, rec domain.Record) (RunnerStop, error) {
	entries, err := r.ports.Record.Entries()
	if err != nil {
		return RunnerKeepGoing, message.Errorf("ランナーの記録を読めない: %w", "The runner cannot read the record: %w", err)
	}
	follow := r.ports.Engine.Follow(ctx, entries, r.ports.Clock.Now())
	for _, note := range follow.Notes {
		r.ports.Log.Line(note)
	}
	for _, e := range follow.Entries {
		if rec, err = r.appendKeep(rec, e); err != nil {
			return RunnerKeepGoing, err
		}
	}
	if follow.Over && !runnerAnyOpen(rec) {
		r.say(message.New("どの周も閉じ、追う PR も無いので、ランナーを終える（OS は起こし直さない）",
			"Every round is closed and there is no PR to follow, so the runner exits (the OS will not restart it)"))
		return RunnerFinished, nil
	}
	if len(follow.Entries) > 0 {
		if entries, err = r.ports.Record.Entries(); err != nil {
			return RunnerKeepGoing, message.Errorf("ランナーの記録を読めない: %w", "The runner cannot read the record: %w", err)
		}
	}
	tickets, err := r.ports.Engine.Tickets(entries, r.ports.Clock.Now())
	if err != nil {
		r.say(message.New("エンジンの券を作れない。次の回りで作り直す: %v", "The engine cannot create tickets. It tries again next cycle: %v", err))
		r.down(r.ports.Clock.Now(), message.New("券を作れない: %v", "cannot create tickets: %v", err).In(r.ports.Language))
		return RunnerKeepGoing, r.silence(rec)
	}
	r.downSince = 0
	byLane := map[string]engine.Ticket{}
	names := rec.Names()
	for _, t := range tickets {
		if !slices.Contains(names, t.Lane) {
			names = append(names, t.Lane)
		}
		byLane[t.Lane] = t
	}
	for _, name := range names {
		if rec, err = r.engineAdvance(rec, rec.Lane(name), byLane); err != nil {
			return RunnerKeepGoing, err
		}
	}
	if err := r.burst(rec); err != nil {
		return RunnerKeepGoing, err
	}
	return RunnerKeepGoing, r.silence(rec)
}

func (r *Runner) engineAdvance(rec domain.Record, lane domain.Lane, tickets map[string]engine.Ticket) (domain.Record, error) {
	now := r.ports.Clock.Now()
	switch lane.State() {
	case domain.UpForReschedule:
		if r.limits.RescheduleExceeded(lane) {
			return r.appendKeep(rec, domain.NewEscalatedEntry(runnerLane(lane, now), domain.RescheduleLimit, lane.LastEnd(), 0))
		}
		if lane.WakeDue(now) {
			return r.appendKeep(rec, domain.NewWokeEntry(runnerLane(lane, now)))
		}
	case domain.Pending:
		t, has := tickets[lane.Name()]
		if lane.Open() || rec.Stall() != "" {
			return rec, nil
		}
		id := lane.Run().Step()
		if has {
			id = t.Run.Step()
		}
		// WHY: 券が無いと先に返すと、上限に着いたレーンがエスカレーションにならず、黙って待ち続ける
		if limit, reached := r.limits.LimitEscalation(runnerLane(lane, now), rec, lane.Name(), id); id != "" && reached {
			return r.appendKeep(rec, limit)
		}
		if !has {
			return rec, nil
		}
		return r.engineTake(rec, lane, t)
	}
	return rec, nil
}

// WHY: 空きは番号と居残りの確かめの前に取る。後に取ると、待つだけでリースが切れるか、居残りで人に上がる
func (r *Runner) engineTake(rec domain.Record, lane domain.Lane, t engine.Ticket) (domain.Record, error) {
	if r.ports.Slot == nil {
		return r.engineIssue(rec, lane, t, nil)
	}
	slot, free, err := r.ports.Slot(t.Run)
	if err == nil && !free && !r.waiting[lane.Name()] {
		r.say(message.New("空き待ち: %s %s", "Waiting for a free slot: %s %s", lane.Name(), t.Run.Step()))
	}
	if r.waiting[lane.Name()] = !free; !free {
		return rec, err
	}
	defer func() { _ = slot.Close() }() // WHY: 子も同じロックを持つ。こちらを閉じないと、子が終わっても空かない
	return r.engineIssue(rec, lane, t, slot)
}

// WHY: 組の番号を記録する前に合図すると、直後に落ちたとき、記録に無い子が動き続ける
func (r *Runner) engineIssue(rec domain.Record, lane domain.Lane, t engine.Ticket, slot io.Closer) (domain.Record, error) {
	now, token := r.ports.Clock.Now(), lane.Token()+1
	if stay, err := r.ports.Occupancy.Occupants(t.Dirs); err != nil || len(stay) > 0 {
		r.say(message.New("起こす前の worktree に居残りがある・確かめられない: %s %s %v",
			"Before launching, processes are left in the worktree or it cannot be checked: %s %s %v",
			lane.Name(), strings.Join(stay, message.New("、", ", ").In(r.ports.Language)), err))
		return r.appendKeep(rec, domain.NewEscalatedEntry(runnerLane(lane, now), domain.Occupied, lane.LastEnd(), 0))
	}
	stamp := domain.NewStamp(now, t.Round, lane.Name(), token)
	lease := r.limits.LeaseUntil(now, t.Run.Step())
	next, err := r.append(domain.NewIssuedEntry(stamp, t.Run, lease).WithSeat(t.Model, t.Seat).WithPlace(t.Cwd, t.Dirs))
	if err != nil {
		return runnerKeep(rec, next, err)
	}
	failed := func(why message.Text, err error) (domain.Record, error) {
		r.say(message.New("%s: %s 番号 %d（%v）", "%s: %s fencing token %d (%v)", why, lane.Name(), token, err))
		ended := domain.NewReapedEntry(stamp, t.Run, domain.NoReply, false).WithSeat(t.Model, t.Seat).WithUsage(domain.NewMissingUsage(why.In(r.ports.Language)))
		return r.appendKeep(next, r.ports.Engine.HandOver(ended, t.Seat))
	}
	order, resultPath, err := r.ports.Engine.Order(t, token, lease)
	if err != nil {
		return failed(message.New("包みの入力を書けなかった", "Could not write the step input"), err)
	}
	child, err := r.ports.Processes.StartHeld(LaunchSpec{Lane: lane.Name(), Cwd: t.Cwd, Token: token, Answer: lane.Answer(), Order: order, Result: resultPath, Slot: slot})
	if err != nil {
		return failed(message.New("起こせなかった", "Could not launch"), err)
	}
	r.mine[lane.Name()], r.results[lane.Name()] = child, resultPath
	spawned, err := r.append(domain.NewSpawnedEntry(stamp, child.Group()))
	if err != nil {
		_, _ = r.ports.Processes.StopGroup(child.Group()) // WHY: 合図の無い子が空きを持ち続けると、ほかの検査が始まらない
		return runnerKeep(next, spawned, err)
	}
	if err := child.Release(); err != nil {
		r.say(message.New("子に合図を送れなかった。リースが切れたら止める: %s（%v）",
			"Could not signal the child process. It is stopped when the lease expires: %s (%v)", lane.Name(), err))
	}
	r.say(message.New("起こした: %s %s 番号 %d", "Launched: %s %s fencing token %d", lane.Name(), t.Run.Step(), token))
	return spawned, nil
}

// WHY: 「結果のファイルが無い」だけでは本当の理由が記録に残らないので、出力の末尾も note に置く
func (r *Runner) engineFinish(ctx context.Context, rec domain.Record, lane domain.Lane, tail string) (domain.Record, error) {
	entries, err := r.ports.Record.Entries()
	if err != nil {
		return rec, message.Errorf("ランナーの記録を読めない: %w", "The runner cannot read the record: %w", err)
	}
	made, err := r.ports.Engine.Record(ctx, entries, lane.Name(), lane.Token(), r.results[lane.Name()])
	if err != nil {
		r.say(message.New("包みの結果を記録できない。返答の無い終わりで閉じる: %s（%v）",
			"Cannot record the step result. Closing it as ended without a reply: %s (%v)", lane.Name(), err))
		stamp := domain.NewStamp(r.ports.Clock.Now(), lane.Round(), lane.Name(), lane.Token())
		end := domain.NewReapedEntry(stamp, lane.Run(), domain.NoReply, false).WithSeat(lane.Model(), "").
			WithUsage(domain.NewMissingUsage(message.New("結果のファイルが無い", "No result file").In(r.ports.Language))).
			WithNote(strings.TrimSpace(tail + "\n" + message.FromError(err).In(r.ports.Language)))
		made = []domain.Entry{r.ports.Engine.HandOver(end, lane.Seat())}
	}
	defer r.forget(lane)
	for _, e := range made {
		next, err := r.append(e)
		if err != nil {
			return runnerKeep(rec, next, err)
		}
		rec = next
	}
	return rec, nil
}

// WHY: 記録を読んで知らせると起こし直しのたびに知らせ直すので、書けた行だけをその場で知らせる
func (r *Runner) notify(e domain.Entry) {
	if r.ports.Notice == nil {
		return
	}
	if t, ok := engine.YourTurnOf(e); ok {
		t.Text = engine.TurnText(e, r.ports.Language)
		if err := r.ports.Notice.Notify(t); err != nil {
			r.say(message.New("人への通知を出せなかった（記録にはある。loopctl status で見る）: レーン %q（%v）",
				"Could not send the notification (it is in the record; see loopctl status): lane %q (%v)", t.Lane, err))
		}
	}
}

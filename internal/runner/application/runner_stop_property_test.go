//declscope:namespace world

package application_test

import (
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/runner/application"
)

func TestAHaltAtAnyMomentEndsTheRunnerOnlyAfterEveryNumberIsClosedAndThenAlways(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		w := newWorld(t)
		r := w.restart()
		for i := w.intn(0, 30); i > 0; i-- {
			if w.coin() {
				r, _ = w.round(r)
			} else {
				w.environment()
			}
		}
		if w.coin() {
			w.crashIn = w.intn(1, 8)
			r, _ = w.round(r)
		}
		w.crashIn = 0
		w.humanAppend(domain.NewInstructionEntry(worldLoop(w), domain.Halt))
		haltedAt := len(w.entries)
		for i := 0; i < 200; i++ {
			var done bool
			if r, done = w.round(r); done {
				for _, name := range w.rec.Names() {
					if w.rec.Lane(name).Open() {
						t.Fatalf("P-STOP-03: 開いた番号があるのに止めたとして終わった: %s", name)
					}
				}
				break
			}
			if i < 20 && w.coin() {
				w.environment()
			} else {
				w.crashIn = 0
			}
			for pgid, p := range w.procs {
				if !p.foreign && (p.released || p.gen < w.gen) {
					w.exited[p.started] = application.ChildEnd{ReplyWritten: w.coin()}
					delete(w.procs, pgid)
				}
			}
			w.now = w.now.Add(worldLease)
			if i == 199 && !w.rec.BootStall() {
				t.Fatalf("P-STOP-03: 止めた後、開いた番号が閉じても終わらない")
			}
		}
		for _, e := range w.entries[haltedAt:] {
			if e.Kind() == domain.Issued {
				t.Fatalf("P-STOP-03: 止めた後に新しく起こした: %s", e.Lane())
			}
		}
	})
}

func TestARetriedLaneIsNotEscalatedAgainBeforeItRunsAgain(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		w := newWorld(t)
		lane := worldLanes[0]
		w.steps[lane] = w.intn(0, 2)
		for i, tok := w.intn(0, 3), int64(1); i > 0; i, tok = i-1, tok+1 {
			stamp := domain.NewStamp(worldNow(w), 1, lane, tok)
			run := domain.NewRun(domain.StepDesign, domain.NewTarget(lane, ""), int(tok))
			w.humanAppend(domain.NewIssuedEntry(stamp, run, worldNow(w).Add(worldSpan)))
			reason := worldPick(w, []domain.Reason{domain.NoReply, domain.PermissionDenied, domain.ReplyRefused})
			w.humanAppend(domain.NewReapedEntry(stamp, run, reason, false).WithNote("断り").WithSeat("sonnet", "").WithUsage(domain.NewUsage(1, 1, 1)))
			w.now = w.now.Add(worldLease)
		}
		cause := worldPick(w, []domain.EscalationCause{domain.LimitReached, domain.RescheduleLimit, domain.RunTimeLimit, domain.TokenLimit,
			domain.ReviewLimit, domain.Occupied, domain.RepeatedDenial})
		w.humanAppend(domain.NewEscalatedEntry(worldLane(w, lane), cause, w.rec.Lane(lane).LastEnd(), 0))
		if w.rec.Lane(lane).State() != domain.Escalated {
			t.Fatalf("エスカレーション済みにできない（試験の組み立ての誤り）: %s", cause)
		}
		w.humanAppend(domain.NewInstructionEntry(worldLane(w, lane), domain.Retry))
		retried := len(w.entries)
		r := w.restart()
		for i := w.intn(1, 8); i > 0; i-- {
			var done bool
			if r, done = w.round(r); done {
				break
			}
			w.now = w.now.Add(worldLease / 2)
		}
		ran := false
		for _, e := range w.entries[retried:] {
			switch {
			case e.Lane() != lane:
			case e.Kind() == domain.Issued:
				ran = true
			case e.Kind() == domain.EscalatedKind && !ran:
				t.Fatalf("P-STOP-04: 「もう一度」の後、起こす前に %s のエスカレーションへ戻った（前は %s）", e.Cause(), cause)
			}
		}
		if w.steps[lane] > 0 && !ran {
			t.Fatalf("P-STOP-04: 「もう一度」の後、券があるのに起こさない")
		}
	})
}

func TestNoRunStartsWhileItsLaneWaitsForTheUsageLimitOrTheLoopIsStopped(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		w := newWorld(t)
		r := w.restart()
		for i := w.intn(1, 60); i > 0; i-- {
			switch w.intn(0, 3) {
			case 0, 1:
				r, _ = w.round(r)
			case 2:
				w.environment()
			default:
				w.human()
			}
		}
		rec := domain.NewRecord()
		wake := map[string]domain.Instant{}
		for _, e := range w.entries {
			switch {
			case e.Kind() == domain.Issued && (rec.Halted() || rec.Stall() != ""):
				t.Fatalf("T-SOF-10: 止めた・ループ全体のエスカレーションの間に起こした: %s", e.Lane())
			case e.Kind() == domain.Issued && wake[e.Lane()] != 0:
				t.Fatalf("T-SOF-10: 使用量の上限で待つレーンを、明けを記録する前に起こした: %s", e.Lane())
			case e.Kind() == domain.Woke && e.At().Before(wake[e.Lane()]):
				t.Fatalf("T-SOF-10: 明けの時刻より前に明けを記録した: %s", e.Lane())
			case e.Kind() == domain.Woke, e.Kind() == domain.InstructionKind:
				delete(wake, e.Lane())
			case e.Kind() == domain.RunEnded && e.Outcome() == domain.Deferred:
				wake[e.Lane()] = e.WakeAt()
			}
			next, err := rec.Apply(e)
			if err != nil {
				t.Fatalf("記録に入った行を読み直せない: %v", err)
			}
			rec = next
		}
	})
}

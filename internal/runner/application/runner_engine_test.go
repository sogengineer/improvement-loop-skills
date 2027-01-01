//declscope:namespace world

package application_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/engine"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/runner/application"
)

type worldEngine struct {
	w      *world
	noDirs bool
	issued func()
}

// WHY: Record の中で数えを減らすと、書く前に落ちた「通す」でステップが尽き、券の無い待ちに残る
func worldLeft(w *world, entries []domain.Entry, lane string) int {
	left := w.steps[lane]
	for _, e := range entries {
		if e.Kind() == domain.RunEnded && e.Lane() == lane && e.Decision() == domain.GatePass {
			left--
		}
	}
	return left
}

func (e worldEngine) InstallGuards(ctx context.Context) error { return e.w.InstallGuards(ctx) }

func (e worldEngine) Tickets(entries []domain.Entry, _ domain.Instant) ([]engine.Ticket, error) {
	if err := e.w.call(); err != nil {
		return nil, err
	}
	if e.w.statusFails {
		return nil, errors.New("券を作れない（試験の誤り）")
	}
	rec, _ := domain.FoldRecord(entries)
	step := e.w.step
	if step == "" {
		step = domain.StepDesign
	}
	var out []engine.Ticket
	for _, l := range worldLanes {
		lane := rec.Lane(l)
		if worldLeft(e.w, entries, l) > 0 && lane.State() == domain.Pending && !lane.Open() {
			t := engine.Ticket{Lane: l, Round: 1, Run: domain.NewRun(step, domain.NewTarget(l, ""), lane.Tries()+1),
				Model: "sonnet", Seat: engine.SeatMain, Cwd: "/wt/" + l, Dirs: []string{"/wt/" + l}}
			if e.noDirs {
				t.Dirs = nil
			}
			out = append(out, t)
		}
	}
	return out, nil
}

var worldFollows = map[*world]engine.Follow{}

func (e worldEngine) Follow(_ context.Context, _ []domain.Entry, _ domain.Instant) engine.Follow {
	if f, ok := worldFollows[e.w]; ok {
		return f
	}
	over := true
	for _, l := range worldLanes {
		over = over && worldLeft(e.w, e.w.entries, l) == 0
	}
	return engine.Follow{Over: over}
}

func (e worldEngine) HandOver(end domain.Entry, _ string) domain.Entry { return end }

func (e worldEngine) Order(t engine.Ticket, _ int64, _ domain.Instant) (string, string, error) {
	if err := e.w.call(); err != nil {
		return "", "", err
	}
	if e.issued != nil {
		e.issued()
	}
	return "/loop/steps/" + t.Lane + ".order.json", "/loop/steps/" + t.Lane + ".result.json", nil
}

func (e worldEngine) Record(_ context.Context, entries []domain.Entry, lane string, token int64, _ string) ([]domain.Entry, error) {
	w := e.w
	if err := w.call(); err != nil {
		return nil, err
	}
	w.records++
	if w.recordFails {
		return nil, errors.New("結果のファイルを読めない（試験の誤り）")
	}
	rec, _ := domain.FoldRecord(entries)
	l := rec.Lane(lane)
	stamp := domain.NewStamp(worldNow(w), 1, lane, token)
	usage := domain.NewUsage(1, 1, 1)
	var end domain.Entry
	switch worldPick(w, []string{"pass", "ask", "refused", "limit", "none"}) {
	case "pass":
		judged, err := domain.NewJudgedEntry(stamp, l.Run(), domain.GatePass, worldLeft(w, entries, lane) == 1, "{}")
		if err != nil {
			return nil, err
		}
		end = judged
	case "ask":
		w.asked[lane] = true
		judged, err := domain.NewJudgedEntry(stamp, l.Run(), domain.GateAsk, false, "{}")
		if err != nil {
			return nil, err
		}
		end = judged
	case "refused":
		end = domain.NewReapedEntry(stamp, l.Run(), domain.ReplyRefused, false).WithNote("欄が無い")
	case "limit":
		end = domain.NewDeferredEntry(stamp, l.Run(), domain.UsageLimit, worldNow(w).Add(worldSpan))
	default:
		return nil, engine.ErrNoOutcome
	}
	return []domain.Entry{end.WithSeat("sonnet", engine.SeatMain).WithUsage(usage)}, nil
}

func TestRunnerKeepsSpecPropertiesWithTheGoEngine(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		w := newWorld(t)
		r := w.restart()
		steps := w.intn(1, 60)
		for i := 0; i < steps; i++ {
			switch w.intn(0, 3) {
			case 0, 1:
				r, _ = w.round(r)
			case 2:
				w.environment()
			default:
				w.human()
			}
			w.checkState()
		}
		w.crashIn = 0
		w.settles(r)
		for _, name := range worldLanes {
			if l := w.rec.Lane(name); !w.rec.Halted() && w.rec.Stall() == "" && worldLeft(w, w.entries, name) == 0 && l.State() == domain.Pending {
				t.Fatalf("ステップが尽きたのに閉じずに待ちに残った: %s", name)
			}
		}
	})
}

func TestADroppedPassDoesNotUseUpTheStep(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		w := newWorld(t)
		e := worldEngine{w: w}
		lane := worldLanes[0]
		w.steps[lane] = 1
		stamp := domain.NewStamp(worldNow(w), 1, lane, 1)
		run := domain.NewRun(domain.StepDesign, domain.NewTarget(lane, ""), 1)
		entries := []domain.Entry{domain.NewIssuedEntry(stamp, run, worldNow(w).Add(worldSpan))}
		if _, err := e.Record(context.Background(), entries, lane, 1, ""); err != nil && !errors.Is(err, engine.ErrNoOutcome) {
			t.Fatal(err)
		}
		reaped := domain.NewReapedEntry(stamp, run, domain.RunnerGone, false).WithUsage(domain.NewMissingUsage("試験"))
		tickets, err := e.Tickets(append(entries, reaped), 0)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, tk := range tickets {
			found = found || tk.Lane == lane
		}
		if !found {
			t.Fatal("書かれなかった「通す」でステップが尽き、券が出ない")
		}
	})
}

func TestRunnerFinishesOnlyWhenTheEngineIsOverAndNoNumberIsOpen(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		w := newWorld(t)
		defer delete(worldFollows, w)
		r := w.restart()
		for i := w.intn(1, 60); i > 0; i-- {
			over := w.coin()
			if over {
				worldFollows[w] = engine.Follow{Over: true}
			} else {
				worldFollows[w] = engine.Follow{}
			}
			var done bool
			switch w.intn(0, 3) {
			case 0, 1:
				r, done = w.round(r)
			case 2:
				w.environment()
			default:
				w.human()
			}
			if !done || w.rec.Halted() {
				continue
			}
			if !over {
				t.Fatal("エンジンが追う物があるとしたのに終わった")
			}
			for _, name := range w.rec.Names() {
				if w.rec.Lane(name).Open() {
					t.Fatalf("開いた番号があるのに終わった: %s", name)
				}
			}
			return
		}
	})
}

func TestAnEndWithoutAnOutcomeRecordsWhy(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		w := newWorld(t)
		w.recordFails = true
		r := w.restart()
		why, ends := "push が断られた: bun: not found", 0
		for i := 0; i < 40; i++ {
			r, _ = w.round(r)
			for pgid, p := range w.procs {
				if p.released {
					w.exited[p.started] = application.ChildEnd{Tail: why}
					delete(w.procs, pgid)
				}
			}
			w.now = w.now.Add(worldLease)
		}
		for _, e := range w.entries {
			switch e.Kind() {
			case domain.RunEnded:
				ends++
				if e.Reason() != domain.NoReply || !strings.HasPrefix(e.Note(), why+"\n") {
					t.Fatalf("終わりの note に理由が無い: %s %q", e.Reason(), e.Note())
				}
			case domain.EscalatedKind:
				if !strings.HasPrefix(e.Note(), why+"\n") {
					t.Fatalf("エスカレーションの note に理由が無い: %s %q", e.Cause(), e.Note())
				}
			}
		}
		if l := w.rec.Lane(worldLanes[0]); ends == 0 || l.State() != domain.Escalated {
			t.Fatalf("返答の無い終わりが続いても止まらない: 終わり %d・%s", ends, l.State())
		}
	})
}

func TestRunnerWritesTheFollowEscalationBeforeFinishing(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		w := newWorld(t)
		escalation := domain.NewEscalatedEntry(worldLoop(w), domain.RunTimeLimit, "", 0).WithNote(engine.FollowEndNote)
		worldFollows[w] = engine.Follow{Over: true, Entries: []domain.Entry{escalation}}
		defer delete(worldFollows, w)
		r := w.restart()
		stop, err := r.Round(context.Background())
		if err != nil || stop != application.RunnerFinished {
			t.Fatalf("終わらない: %v %v", stop, err)
		}
		if w.rec.Stall() != domain.RunTimeLimit {
			t.Fatalf("1枚を書いていない: %s", w.rec.Stall())
		}
	})
}

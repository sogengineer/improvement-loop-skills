//declscope:namespace world

package application_test

import (
	"context"
	"errors"
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/engine"
	"github.com/sogengineer/improvement-loop-skills/internal/runner/application"
)

type worldNotices struct {
	w     *world
	sent  map[int]int
	lost  map[int]bool
	fails bool
}

func (n *worldNotices) Notify(t engine.YourTurn) error {
	i := len(n.w.entries) - 1
	if i < 0 {
		n.w.t.Fatalf("記録に行が無いのに通知した: %+v", t)
	}
	if got, ok := engine.YourTurnOf(n.w.entries[i]); !ok || got != t {
		n.w.t.Fatalf("いま書けた人の番の行でない物で通知した: %d %+v", i, t)
	}
	n.sent[i]++
	if n.fails && n.w.coin() {
		return errors.New("通知のコマンドが落ちた（試験）")
	}
	return nil
}

func (n *worldNotices) restart() *application.Runner {
	w := n.w
	w.crashed, w.crashIn = false, 0
	for pgid, p := range w.procs {
		if !p.foreign && !p.released && p.gen == w.gen && w.coin() {
			delete(w.procs, pgid)
		}
	}
	w.gen++
	ports := application.RunnerPorts{Record: w, Engine: worldEngine{w: w}, Processes: w, Occupancy: w,
		Clock: w, Log: w, Binary: w, Preflight: w, Notice: n}
	r, before := application.NewRunner(ports, worldLimits()), len(w.entries)
	if err := r.Start(context.Background(), false); err != nil {
		n.crashedAfter(before)
		if !w.crashed && !errors.Is(err, errWorldCrash) {
			w.t.Fatalf("起きる手順が誤りを返した: %v", err)
		}
		return n.restart()
	}
	return r
}

// WHY: 落ちた世界は落ちた後の口をどれも断るので、落ちた回りが書いた最後の行だけが、書いた直後に落ちてランナーが書けたと知らない行になりうる
func (n *worldNotices) crashedAfter(before int) {
	if last := len(n.w.entries) - 1; n.w.crashed && last >= before {
		n.lost[last] = true
	}
}

func (n *worldNotices) round(r *application.Runner) *application.Runner {
	before := len(n.w.entries)
	stop, err := r.Round(context.Background())
	n.crashedAfter(before)
	if n.w.crashed || errors.Is(err, errWorldCrash) || stop == application.RunnerDrained {
		n.w.replaced = false
		return n.restart()
	}
	if err != nil {
		n.w.t.Fatalf("回りが誤りを返した（通知が落ちてもループは止めない）: %v", err)
	}
	return r
}

func TestRunnerNotifiesEachYourTurnLineOnceAcrossRestarts(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		w := newWorld(t)
		n := &worldNotices{w: w, sent: map[int]int{}, lost: map[int]bool{}, fails: w.coin()}
		r := n.restart()
		for i := w.intn(1, 80); i > 0; i-- {
			switch w.intn(0, 3) {
			case 0, 1:
				r = n.round(r)
			case 2:
				w.environment()
			default:
				w.human()
			}
			w.checkState()
		}
		for i, e := range w.entries {
			_, turn := engine.YourTurnOf(e)
			switch {
			case n.sent[i] > 1:
				t.Fatalf("同じ行で %d 回通知した: %d %s", n.sent[i], i, e.Kind())
			case turn && n.sent[i] == 0 && !n.lost[i]:
				t.Fatalf("人の番の行を書いたのに通知していない: %d %s %s", i, e.Kind(), e.Lane())
			}
		}
	})
}

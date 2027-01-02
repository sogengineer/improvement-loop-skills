//declscope:namespace world

package application_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"testing"
	"time"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/runner/application"
)

type slotWorld struct {
	w    *world
	kids map[string]*slotLock
	mine []*slotLock
}

// WHY: OS のロックと同じく、ランナーか子のどちらかが持つ間は空かない。片方だけを見ると上限を超える
type slotLock struct {
	closed, freed bool
}

func (l *slotLock) Close() error {
	l.closed = true
	return nil
}

func (s *slotWorld) of(p *worldProc) *slotLock {
	if p.token == 0 || p.foreign {
		return nil
	}
	return s.kids[p.started]
}

func (s *slotWorld) running() int {
	n := 0
	for _, p := range s.w.procs {
		if l := s.of(p); p.token > 0 && !p.foreign && (l == nil || !l.freed) {
			n++
		}
	}
	return n
}

func (s *slotWorld) held() bool {
	for _, p := range s.w.procs {
		if l := s.of(p); l != nil && !l.freed {
			return true
		}
	}
	for _, l := range s.mine {
		if !l.closed {
			return true
		}
	}
	return false
}

func (s *slotWorld) slot(domain.Run) (io.Closer, bool, error) {
	if s.held() {
		return nil, false, nil
	}
	l := &slotLock{}
	s.mine = append(s.mine, l)
	s.kids[fmt.Sprintf("s%d", s.w.starts+1)] = l
	return l, true, nil
}

func (s *slotWorld) start() *application.Runner {
	for {
		s.w.crashed, s.w.crashIn, s.w.replaced, s.mine = false, 0, false, nil
		for pgid, p := range s.w.procs {
			if !p.foreign && !p.released && p.gen == s.w.gen {
				delete(s.w.procs, pgid)
			}
		}
		s.w.gen++
		ports := s.w.ports()
		ports.Slot = s.slot
		if r := application.NewRunner(ports, worldLimits()); r.Start(context.Background(), false) == nil {
			return r
		}
	}
}

func newSlotWorld(t *rapid.T) *slotWorld {
	s := &slotWorld{w: newWorld(t), kids: map[string]*slotLock{}}
	s.w.step = domain.StepCheck
	return s
}

func TestHeavyChecksNeverOverlapAndTheNextOneGoesOnAfterAnyCrash(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		s := newSlotWorld(t)
		r := s.start()
		steps := s.w.intn(1, 60)
		for i := 0; i < steps; i++ {
			switch s.w.intn(0, 4) {
			case 0, 1:
				stop, err := r.Round(context.Background())
				if s.w.crashed || errors.Is(err, errWorldCrash) || stop == application.RunnerDrained {
					r = s.start()
				} else if err != nil {
					t.Fatal(err)
				}
			case 2:
				s.w.environment()
			case 3:
				s.w.human()
			default:
				if _, p, ok := s.w.pick(func(p *worldProc) bool { return s.of(p) != nil && p.released }); ok {
					s.of(p).freed = true
				}
			}
			if n := s.running(); n > 1 {
				t.Fatalf("重い検査が同時に %d 本走った", n)
			}
			s.w.checkState()
		}
		s.w.crashIn, s.w.replaced = 0, false
		s.w.settles(r)
	})
}

func TestOccupantsAreAskedOnlyWithASlotAndARefusalGivesItBack(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		s := newSlotWorld(t)
		r := s.start()
		other := &slotLock{}
		s.mine = append(s.mine, other)
		s.w.procs[1], s.w.procs[2] = &worldProc{lane: "a", gen: -1}, &worldProc{lane: "b", gen: -1}
		before := len(s.w.entries)
		waits := s.w.intn(1, 5)
		for i := 0; i < waits; i++ {
			if _, err := r.Round(context.Background()); err != nil {
				t.Fatal(err)
			}
		}
		if len(s.w.entries) != before {
			t.Fatalf("空きを待つ間に居残りを確かめ、記録の行を書いた: %v", s.w.entries[before:])
		}
		delete(s.w.procs, 2)
		other.closed = true
		if _, err := r.Round(context.Background()); err != nil {
			t.Fatal(err)
		}
		if a, b := s.w.rec.Lane("a"), s.w.rec.Lane("b"); a.State() != domain.Pending || a.Token() != 0 || !b.Open() {
			t.Fatalf("居残りで断った後に空きが戻らず、次が始まらない: a %s 番号 %d・b %s", a.State(), a.Token(), b.State())
		}
		pgid, p, ok := s.w.pick(func(p *worldProc) bool { return p.lane == "b" && p.released })
		if !ok {
			t.Fatal("起こした子がいない")
		}
		s.of(p).freed, s.w.steps["b"] = true, 0
		s.w.exited[p.started] = application.ChildEnd{}
		delete(s.w.procs, pgid)
		s.w.now = s.w.now.Add(time.Minute)
		if _, err := r.Round(context.Background()); err != nil {
			t.Fatal(err)
		}
		if a := s.w.rec.Lane("a"); a.State() != domain.Escalated || a.Token() != 0 {
			t.Fatalf("空きが戻って1分を過ぎた後に、残りのあるレーンが起きずに人に上がらない: %s 番号 %d", a.State(), a.Token())
		}
	})
}

func TestWaitingForASlotUsesNoLeaseNoTimeAndNoTry(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		s := newSlotWorld(t)
		r := s.start()
		other := &slotLock{}
		s.mine = append(s.mine, other)
		before := len(s.w.entries)
		rounds := s.w.intn(1, 40)
		for i := 0; i < rounds; i++ {
			if _, err := r.Round(context.Background()); err != nil {
				t.Fatal(err)
			}
			s.w.now = s.w.now.Add(worldLease)
		}
		if len(s.w.entries) != before || s.w.starts != 0 {
			t.Fatalf("空きを待つ間に、番号・試行・エスカレーションを記録した: %v", s.w.entries[before:])
		}
		other.closed = true
		if _, err := r.Round(context.Background()); err != nil {
			t.Fatal(err)
		}
		if l := s.w.rec.Lane("a"); !l.Open() || l.Token() != 1 || l.RanFor() != 0 || l.LeaseUntil() != worldNow(s.w).Add(worldSpan) {
			t.Fatalf("空いた後に、まるごとのリースで起こさない: %s 番号 %d リース %d", l.State(), l.Token(), l.LeaseUntil())
		}
	})
}

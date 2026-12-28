//declscope:namespace world

package application_test

import (
	"context"
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/runner/application"
)

func TestAChildWhoseSpawnIsRefusedGivesTheSlotBack(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		s := newSlotWorld(t)
		ports, lost := s.w.ports(), false
		ports.Slot = s.slot
		ports.Engine = worldEngine{w: s.w, issued: func() {
			if !lost {
				lost = true
				s.w.entries = s.w.entries[:len(s.w.entries)-1]
				s.w.rec, _ = domain.FoldRecord(s.w.entries)
			}
		}}
		r := application.NewRunner(ports, worldLimits())
		if err := r.Start(context.Background(), false); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 2; i++ {
			if _, err := r.Round(context.Background()); err != nil {
				t.Fatal(err)
			}
		}
		if !lost || s.running() != 1 || (!s.w.rec.Lane("a").Open() && !s.w.rec.Lane("b").Open()) {
			t.Fatalf("記録に入らなかった子が空きを持ったまま残り、次が始まらない: 動いている数 %d", s.running())
		}
	})
}

func TestNoHumanEntryRefusesTheSpawnOfAnIssuedNumber(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		w := newWorld(t)
		lanes := []string{"r1/t", "r1/t/s1", "r1/t/s2"}
		apply := func(e domain.Entry) bool {
			next, err := w.rec.Apply(e)
			if err == nil {
				w.rec = next
			}
			return err == nil
		}
		people := func() {
			for i := w.intn(0, 8); i > 0; i-- {
				stamp := domain.NewStamp(worldNow(w), 1, worldPick(w, lanes), 0)
				apply(worldPick(w, []domain.Entry{
					domain.NewAnsweredEntry(stamp, "{}"),
					domain.NewInstructionEntry(stamp, domain.Retry),
					domain.NewInstructionEntry(stamp, domain.Abandon),
					domain.NewInstructionEntry(worldLoop(w), domain.Halt),
					domain.NewBootedEntry(worldNow(w), true),
				}))
			}
		}
		for _, lane := range lanes {
			if w.coin() {
				apply(domain.NewEscalatedEntry(domain.NewStamp(worldNow(w), 1, lane, 0), domain.Occupied, "", 0))
			}
		}
		people()
		lane := worldPick(w, lanes)
		stamp := domain.NewStamp(worldNow(w), 1, lane, w.rec.Lane(lane).Token()+1)
		if !apply(domain.NewIssuedEntry(stamp, domain.NewRun(domain.StepCheck, domain.NewTarget("t", ""), 1), worldNow(w).Add(worldSpan))) {
			return
		}
		people()
		if !apply(domain.NewSpawnedEntry(stamp, domain.NewGroup(1, "s1"))) {
			t.Fatalf("人の指示の後に、起こした子の組を記録できない: %s %s", lane, w.rec.Lane(lane).State())
		}
	})
}

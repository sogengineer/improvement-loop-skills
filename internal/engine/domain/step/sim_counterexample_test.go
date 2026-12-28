//declscope:namespace sim

package step_test

import (
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/progress"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/step"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func TestPublishOnlyAfterTheLatestDesignIsBuiltAndReviewed(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		sim := newLoopSim(1)
		for i := 0; i < 200; i++ {
			starts := step.Next(sim.fold(), sim.lanes)
			for _, st := range starts {
				if st.Run().Step() == domain.StepPublish && st.Run().Target().Slice() == "" {
					simCheckSinceDesign(r, sim, st)
				}
			}
			if len(starts) == 0 {
				return
			}
			sim.run(r, rapid.SampledFrom(starts).Draw(r, "start"))
		}
	})
}

func simCheckSinceDesign(r *rapid.T, sim *loopSim, st step.Start) {
	lane := st.Lane()
	done := map[string]bool{}
	passed := map[domain.StepID]bool{}
	var slices []progress.Slice
	for _, e := range sim.entries {
		if e.Kind() != domain.RunEnded || e.Decision() != domain.GatePass || (e.Lane() != lane && domain.ThemeOf(e.Lane()) != lane) {
			continue
		}
		switch id := e.Run().Step(); {
		case id == domain.StepDesign:
			slices, done, passed = sim.read(e).Slices(), map[string]bool{}, map[domain.StepID]bool{}
		case id == domain.StepImplement && e.Run().Target().Slice() != "":
			done[e.Run().Target().Slice()] = true
		default:
			passed[id] = true
		}
	}
	for _, s := range slices {
		if !done[s.ID()] {
			r.Fatalf("%s: 最後の設計のスライス %s を取り込まずに PR を起こせる", lane, s.ID())
		}
	}
	for _, id := range []domain.StepID{domain.StepCheck, domain.StepReview, domain.StepAccept} {
		if !passed[id] {
			r.Fatalf("%s: 最後の設計の後に %s を通さずに PR を起こせる", lane, id)
		}
	}
}

func TestRetroWaitsForEveryThemeToClose(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		sim := newLoopSim(rapid.IntRange(1, 2).Draw(r, "rounds"))
		for i := 0; i < 200; i++ {
			p := sim.fold()
			starts := step.Next(p, sim.lanes)
			for _, st := range starts {
				if st.Run().Step() != domain.StepRetro {
					continue
				}
				for _, name := range p.Round(st.Round()).Themes() {
					if th, _ := p.Theme(st.Round(), name); !th.Closed() {
						r.Fatalf("テーマ %s が閉じていないのに、周 %d を閉じるステップを起こせる", name, st.Round())
					}
				}
			}
			if len(starts) == 0 {
				return
			}
			sim.run(r, rapid.SampledFrom(starts).Draw(r, "start"))
		}
	})
}

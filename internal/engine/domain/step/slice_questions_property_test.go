//declscope:namespace judge

package step_test

import (
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/progress"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/step"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func TestAThemeLaneNeverMovesPastASliceThatIsStillWaitingForAnAnswer(t *testing.T) {
	ids := []string{"a", "b", "c"}
	rapid.Check(t, func(rt *rapid.T) {
		entries := []domain.Entry{domain.NewLoopStartedEntry(1, "test", "digest", 1),
			judgeEnded("r1", domain.NewRun(domain.StepIntake, domain.NewTarget("", ""), 1), domain.GatePass),
			judgeEnded("r1/t", judgeRun(domain.StepDesign, ""), domain.GatePass)}
		asking, done := 0, 0
		for _, id := range ids {
			switch rapid.SampledFrom([]string{"ready", "asking", "done"}).Draw(rt, id) {
			case "asking":
				entries = append(entries, judgeEnded("r1/t/"+id, judgeRun(domain.StepImplement, id), domain.GateAsk))
				asking++
			case "done":
				entries = append(entries, judgeEnded("r1/t/"+id, judgeRun(domain.StepImplement, id), domain.GatePass))
				done++
			}
		}
		p := progress.FoldWith(entries, func(e domain.Entry) progress.Reading {
			switch e.Run().Step() {
			case domain.StepIntake:
				return progress.NewIntakeReading([]progress.Adopted{progress.NewAdopted("t", "ai")})
			case domain.StepDesign:
				slices := make([]progress.Slice, 0, len(ids))
				for _, id := range ids {
					slices = append(slices, progress.NewSlice(id, nil, []string{id + ".go"}))
				}
				return progress.NewDesignReading(slices, []string{"c1"})
			}
			return progress.Reading{}
		})
		themeLane := false
		for _, s := range step.Next(p, func(string) (bool, bool) { return true, false }) {
			if s.Lane() == "r1/t" {
				themeLane = true
			}
			if p.Lane(s.Lane()).Asking() {
				rt.Fatalf("答え待ちのスライス %s を起こした", s.Lane())
			}
		}
		if themeLane != (done == len(ids)) || (asking > 0 && themeLane) {
			rt.Fatalf("スライス（答え待ち %d・済み %d）のとき、テーマのレーンを起こす %v", asking, done, themeLane)
		}
	})
}

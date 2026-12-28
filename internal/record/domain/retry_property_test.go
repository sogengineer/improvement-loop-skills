//declscope:namespace hunt

package domain_test

import (
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func TestAnyEscalatedLaneCanBeContinuedByTheHumanRetryAndRunsAgain(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		h := newHuntRec()
		lane := rapid.SampledFrom([]string{"r1", "r1/t", "r1/t/s1", "r1/t/main-1"}).Draw(rt, "lane")
		step := rapid.SampledFrom(huntSteps).Draw(rt, "step")
		for i := rapid.IntRange(0, 3).Draw(rt, "failed"); i > 0; i-- {
			tok := h.rec.Lane(lane).Token() + 1
			run := domain.NewRun(step, domain.NewTarget("t", ""), 1)
			h.apply(domain.NewIssuedEntry(h.stamp(lane, tok), run, h.at.Add(domain.Hour)))
			h.apply(domain.NewReapedEntry(h.stamp(lane, tok), run, domain.NoReply, false).WithSeat("m", "").WithUsage(domain.NewUsage(1, 0, 0)))
		}
		cause := rapid.SampledFrom(domain.EscalationCauses()).Draw(rt, "cause")
		if !h.apply(domain.NewEscalatedEntry(h.stamp(lane, 0), cause, domain.NoReply, 0)) {
			rt.Fatalf("待ちのレーンをエスカレーション済みにできない: %s", cause)
		}
		l := h.rec.Lane(lane)
		can := map[domain.Instruction]bool{}
		for _, i := range l.Instructions() {
			can[i] = true
		}
		if l.State() != domain.Escalated || !can[domain.Retry] || can[domain.Abandon] != (l.Theme() != "") {
			rt.Fatalf("%s（%s）: 状態 %s・人が出せる指示 %v", lane, cause, l.State(), l.Instructions())
		}
		if !h.apply(domain.NewInstructionEntry(h.stamp(lane, 0), domain.Retry)) {
			rt.Fatalf("エスカレーション済みの %s が「もう一度」を受けない", lane)
		}
		l = h.rec.Lane(lane)
		if l.State() != domain.Pending || l.Total() != 0 || l.Rescheduled() != 0 || l.Cause() != "" {
			rt.Fatalf("もう一度の後の状態 %s・合計 %d・訳 %q", l.State(), l.Total(), l.Cause())
		}
		for _, id := range huntSteps {
			if l.TriesAt(id) != 0 {
				rt.Fatalf("もう一度の後も %s の試行が %d", id, l.TriesAt(id))
			}
		}
		if !h.run(lane, step, domain.GateRedo, false, 1) {
			rt.Fatalf("もう一度の後にレーンが実行を起こせない")
		}
	})
}

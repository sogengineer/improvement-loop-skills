//declscope:namespace wait

package metrics_test

import (
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/metrics"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/progress"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func waitRun() domain.Run { return domain.NewRun(domain.StepDesign, domain.NewTarget("t", ""), 1) }

func waitStamp(at domain.Instant) domain.Stamp { return domain.NewStamp(at, 1, "r1/t", 1) }

func waitLine(kind string, at domain.Instant) domain.Entry {
	switch kind {
	case "deferred":
		return domain.NewDeferredEntry(waitStamp(at), waitRun(), domain.UsageLimit, at+1)
	case "asked":
		e, _ := domain.NewJudgedEntry(waitStamp(at), waitRun(), domain.GateAsk, false, "{}") // WHY: 問う は知っている値
		return e
	case "issued":
		return domain.NewIssuedEntry(waitStamp(at), waitRun(), at+1)
	case "woke":
		return domain.NewWokeEntry(waitStamp(at))
	case "answered":
		return domain.NewAnsweredEntry(waitStamp(at), "{}")
	case "escalated":
		return domain.NewEscalatedEntry(waitStamp(at), domain.RescheduleLimit, domain.UsageLimit, 0)
	}
	return domain.NewInstructionEntry(waitStamp(at), domain.Abandon)
}

func waitCount(lines ...domain.Entry) metrics.Figures {
	return metrics.Count(lines, progress.FoldWith(nil, nil), 1)
}

func TestWaitsAreCountedByKind(t *testing.T) {
	cases := []struct {
		name                         string
		lines                        []domain.Entry
		reschedule, escalation, answ domain.Span
	}{
		{"明けを書かずに起こした", []domain.Entry{waitLine("deferred", 10), waitLine("issued", 70)}, 60, 0, 0},
		{"再スケジュールの上限でエスカレーション", []domain.Entry{waitLine("deferred", 10), waitLine("escalated", 40), waitLine("issued", 100)}, 30, 60, 0},
		{"エスカレーションを「やめる」で閉じた", []domain.Entry{waitLine("escalated", 10), waitLine("abandon", 50)}, 0, 40, 0},
		{"答え待ちを「やめる」で閉じた", []domain.Entry{waitLine("asked", 10), waitLine("abandon", 50)}, 0, 0, 40},
	}
	for _, c := range cases {
		f := waitCount(c.lines...)
		if f.RescheduleWait() != c.reschedule || f.EscalationWait() != c.escalation || f.AnswerWait() != c.answ {
			t.Errorf("%s: 再スケジュール %d・エスカレーション %d・答え %d（期待 %d・%d・%d）", c.name, f.RescheduleWait(), f.EscalationWait(), f.AnswerWait(),
				c.reschedule, c.escalation, c.answ)
		}
	}
}

func TestWaitsDoNotDependOnLineOrder(t *testing.T) {
	kinds := []string{"deferred", "asked", "issued", "woke", "answered", "escalated", "abandon"}
	rapid.Check(t, func(r *rapid.T) {
		n := rapid.IntRange(1, 12).Draw(r, "lines")
		var lines []domain.Entry
		for i := 0; i < n; i++ {
			lines = append(lines, waitLine(rapid.SampledFrom(kinds).Draw(r, "kind"), domain.Instant(10*(i+1))))
		}
		order := rapid.Permutation(lines).Draw(r, "order")
		a, b := waitCount(lines...), waitCount(order...)
		if a.AnswerWait() != b.AnswerWait() || a.RescheduleWait() != b.RescheduleWait() || a.EscalationWait() != b.EscalationWait() {
			r.Fatalf("並び順で時間が変わった: %d/%d/%d と %d/%d/%d", a.AnswerWait(), a.RescheduleWait(), a.EscalationWait(),
				b.AnswerWait(), b.RescheduleWait(), b.EscalationWait())
		}
	})
}

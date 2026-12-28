//declscope:namespace world

package application_test

import (
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func TestStepRetriesSurviveOtherStepsAndEscalateWithoutATicket(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		w := newWorld(t)
		w.steps["a"] = 1
		r := w.restart()
		publish, check := domain.NewRun(domain.StepPublish, domain.NewTarget("a", ""), 1), domain.NewRun(domain.StepCheck, domain.NewTarget("a", ""), 1)
		for tok := int64(1); tok <= 3; tok++ {
			run, d := publish, domain.GateRedo
			if tok == 2 {
				run, d = check, domain.GatePass
			}
			stamp := domain.NewStamp(worldNow(w), 1, "a", tok)
			end, err := domain.NewJudgedEntry(stamp, run, d, false, "{}")
			if err != nil {
				t.Fatal(err)
			}
			w.humanAppend(domain.NewIssuedEntry(stamp, run, worldNow(w).Add(worldSpan)).WithSeat("sonnet", "").WithPlace("/wt/a", []string{"/wt/a"}))
			w.humanAppend(end.WithSeat("sonnet", "").WithUsage(domain.NewUsage(1, 1, 1)))
		}
		w.round(r)
		if l := w.rec.Lane("a"); l.State() != domain.Escalated || l.Cause() != domain.LimitReached || l.TriesAt(domain.StepPublish) != 2 {
			t.Fatalf("⑦ のやり直し2回（間に ④ の通過）で上限のエスカレーションにならない: %s %q 試行 %d", l.State(), l.Cause(), l.TriesAt(domain.StepPublish))
		}
	})
}

func TestTheGoEngineRoundStopsAtTheThemeTotal(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		w := newWorld(t)
		r := w.restart()
		run := domain.NewRun(domain.StepImplement, domain.NewTarget("t", ""), 1)
		for _, lane := range []string{"r1/t/s1", "r1/t/s2", "r1/t/s3", "r1/t/s4"} {
			stamp := domain.NewStamp(worldNow(w), 1, lane, 1)
			end, err := domain.NewJudgedEntry(stamp, run, domain.GatePass, false, "{}")
			if err != nil {
				t.Fatal(err)
			}
			w.humanAppend(domain.NewIssuedEntry(stamp, run, worldNow(w).Add(worldSpan)).WithSeat("sonnet", "").WithPlace("/wt/t", []string{"/wt/t"}))
			w.humanAppend(end.WithSeat("sonnet", "").WithUsage(domain.NewUsage(1, 1, 1)))
		}
		w.round(r)
		l := w.rec.Lane("r1/t/s1")
		if l.State() != domain.Escalated || l.Cause() != domain.LimitReached {
			t.Fatalf("テーマ全体の試行の合計が上限に着いても、Go のエンジンの道でエスカレーションにならない: %s %q", l.State(), l.Cause())
		}
		for i := len(w.entries) - 1; i >= 0; i-- {
			if e := w.entries[i]; e.Kind() == domain.EscalatedKind && e.Lane() == "r1/t/s1" {
				if e.Note() != domain.ThemeLimitNote {
					t.Fatalf("テーマ全体の上限のエスカレーションが note で分からない: %q", e.Note())
				}
				return
			}
		}
		t.Fatal("エスカレーションの行が記録に無い")
	})
}

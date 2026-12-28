//declscope:namespace world

package application_test

import (
	"context"
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/runner/application"
)

func TestAnyStepAtItsLimitEscalatesWhateverTheTicket(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		w := newWorld(t)
		limits := worldLimits().WithThemeTries(100).WithStep(domain.StepCheck, 3, worldSpan).WithStep(domain.StepImplement, 5, worldSpan)
		r := application.NewRunner(w.ports(), limits)
		if err := r.Start(context.Background(), false); err != nil {
			t.Fatal(err)
		}
		check, fix := domain.NewRun(domain.StepCheck, domain.NewTarget("a", ""), 1), domain.NewRun(domain.StepImplement, domain.NewTarget("a", ""), 1)
		backs, passes := w.intn(1, 3), 0
		tok := int64(0)
		end := func(run domain.Run, d domain.GateDecision) {
			tok++
			stamp := domain.NewStamp(worldNow(w), 1, "a", tok)
			e, err := domain.NewJudgedEntry(stamp, run, d, false, "{}")
			if err != nil {
				t.Fatal(err)
			}
			w.humanAppend(domain.NewIssuedEntry(stamp, run, worldNow(w).Add(worldSpan)).WithSeat("sonnet", "").WithPlace("/wt/a", []string{"/wt/a"}))
			w.humanAppend(e.WithSeat("sonnet", "").WithUsage(domain.NewUsage(1, 1, 1)))
		}
		for i := 1; i <= backs; i++ {
			end(check, domain.GateBack)
			if i < backs || w.coin() {
				end(fix, domain.GatePass)
				passes++
			}
		}
		w.step = worldPick(w, []domain.StepID{domain.StepImplement, domain.StepCheck})
		w.steps["a"] = passes
		if w.coin() {
			w.steps["a"]++
		}
		w.round(r)
		l := w.rec.Lane("a")
		atLimit := l.TriesAt(domain.StepCheck) >= 3
		if atLimit && (l.State() != domain.Escalated || l.Cause() != domain.LimitReached) {
			t.Fatalf("検査の数え %d が上限に着いたのに、エスカレーションにならない: %s %q（券のステップ %s・残り %d）", l.TriesAt(domain.StepCheck), l.State(), l.Cause(), w.step, w.steps["a"]-passes)
		}
		if atLimit && l.Token() != tok {
			t.Fatalf("検査が上限に着いたのに、また起こした: 番号 %d", l.Token())
		}
		if !atLimit && l.State() == domain.Escalated {
			t.Fatalf("検査の数え %d は上限の前なのに、エスカレーションにした", l.TriesAt(domain.StepCheck))
		}
	})
}

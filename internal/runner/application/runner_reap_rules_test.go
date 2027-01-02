//declscope:namespace world

package application_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/runner/application"
)

func TestAnUnconfirmedStopEscalatesInsteadOfStartingAgain(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		w := newWorld(t)
		w.steps["a"], w.steps["b"] = 5, 5
		ports := w.ports()
		ports.Engine = worldEngine{w: w, noDirs: true}
		r := application.NewRunner(ports, worldLimits())
		if err := r.Start(context.Background(), false); err != nil {
			t.Fatal(err)
		}
		worldIssueA(w, r)
		w.unconfirmedStop = true
		r = application.NewRunner(ports, worldLimits())
		if err := r.Start(context.Background(), false); err != nil {
			t.Fatal(err)
		}
		if w.coin() {
			w.now = w.now.Add(2 * worldLease)
		}
		r, _ = w.round(r)
		w.now = w.now.Add(time.Minute)
		w.round(r)
		kids := 0
		for _, p := range w.procs {
			if !p.foreign && p.lane == "a" {
				kids++
			}
		}
		if l := w.rec.Lane("a"); l.State() != domain.Escalated || l.Cause() != domain.Occupied || kids != 1 || !strings.Contains(l.LastNote(), "確かめられない") {
			t.Fatalf("前の子の組が止まったか確かめられないのに、エスカレーションにしない・また起こした: %s %q 番号 %d 組 %d", l.State(), l.Cause(), l.Token(), kids)
		}
	})
}

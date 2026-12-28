//declscope:namespace steering

package domain_test

import (
	"fmt"
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

const steeringAt = domain.Instant(1797552000000)

func steeringSeen(l domain.Lane) string {
	tries := make([]int, 0, len(domain.StepIDs()))
	for _, id := range domain.StepIDs() {
		tries = append(tries, l.TriesAt(id))
	}
	return fmt.Sprint(l.State(), l.Token(), l.Open(), l.Group(), tries, l.Total(), l.Rescheduled(), l.Done(), l.Answer(), l.Run(), l.LeaseUntil(),
		l.WakeAt(), l.LastEnd(), l.LastNote(), l.Cause(), l.RanFor(), l.Tokens(), l.Waited(), l.SameDenial(), l.Instructions())
}

func steeringDraw(r *rapid.T, lane domain.Lane) domain.Entry {
	name, open := lane.Name(), lane.Open()
	run := domain.NewRun(rapid.SampledFrom([]domain.StepID{domain.StepImplement, domain.StepReview, domain.StepPublish}).Draw(r, "step"), domain.NewTarget("a", ""), 1)
	next := domain.NewStamp(steeringAt, 1, name, lane.Token()+1)
	stamp := domain.NewStamp(steeringAt, 1, name, lane.Token())
	kind := rapid.IntRange(0, 5).Draw(r, "kind")
	switch {
	case !open && kind < 3:
		return domain.NewIssuedEntry(next, run, steeringAt.Add(domain.Hour))
	case !open && kind == 3:
		return domain.NewAnsweredEntry(stamp, "{}")
	case !open && kind == 4:
		return domain.NewInstructionEntry(stamp, rapid.SampledFrom([]domain.Instruction{domain.Retry, domain.Abandon}).Draw(r, "instruction"))
	case !open:
		return domain.NewWokeEntry(stamp)
	case kind == 0:
		return domain.NewDeferredEntry(stamp, lane.Run(), domain.UsageLimit, steeringAt.Add(domain.Minute))
	case kind == 1:
		return domain.NewReapedEntry(stamp, lane.Run(), domain.NoReply, rapid.Bool().Draw(r, "occupied"))
	}
	decision := rapid.SampledFrom([]domain.GateDecision{domain.GatePass, domain.GateRedo, domain.GateBack, domain.GateAsk}).Draw(r, "decision")
	e, err := domain.NewJudgedEntry(stamp, lane.Run(), decision, lane.Run().Step() == domain.StepPublish, "{}")
	if err != nil {
		r.Fatal(err)
	}
	return e
}

func TestSteeringChangesNothingButThePublishStart(t *testing.T) {
	const name = "r1/a"
	rapid.Check(t, func(r *rapid.T) {
		steered, plain, waiting := domain.NewRecord(), domain.NewRecord(), false
		for i := rapid.IntRange(1, 60).Draw(r, "lines"); i > 0; i-- {
			if rapid.IntRange(0, 2).Draw(r, "steer") == 0 {
				l := steered.Lane(name)
				next, err := steered.Apply(domain.NewSteeredEntry(domain.NewStamp(steeringAt, 1, name, 0), "指定"))
				if refuse := l.State() == domain.Closed || l.Open() && l.Run().Step() == domain.StepPublish; refuse != (err != nil) {
					r.Fatalf("%s・%s のときの指定の受け方が違う: %v", l.State(), l.Run().Step(), err)
				}
				steered, waiting = next, waiting || err == nil
			}
			e := steeringDraw(r, plain.Lane(name))
			with, errWith := steered.Apply(e)
			without, errWithout := plain.Apply(e)
			publish := e.Kind() == domain.Issued && e.Run().Step() == domain.StepPublish
			if publish && waiting && errWithout == nil {
				if errWith == nil {
					r.Fatal("まだ見ていない指定があるのに、公開の起動を受けた")
				}
				continue
			}
			if (errWith == nil) != (errWithout == nil) {
				r.Fatalf("%s の受け方が、指定の有無で違う: %v・%v", e.Kind(), errWith, errWithout)
			}
			steered, plain, waiting = with, without, waiting && (e.Kind() != domain.Issued || errWith != nil)
			if a, b := steeringSeen(steered.Lane(name)), steeringSeen(plain.Lane(name)); a != b {
				r.Fatalf("指定の行でレーンが変わった:\n%s\n%s", a, b)
			}
			if a, b := steered.ThemeUse(name), plain.ThemeUse(name); a != b {
				r.Fatalf("指定の行でテーマの使った量が変わった: %+v・%+v", a, b)
			}
		}
	})
}

func TestOnlyAThemeLaneTakesSteering(t *testing.T) {
	for lane, want := range map[string]bool{"r1/a": true, "r1": false, "r1/a/s1": false, "r1/a/main-1": false, "": false} {
		_, err := domain.NewRecord().Apply(domain.NewSteeredEntry(domain.NewStamp(steeringAt, 1, lane, 0), "指定"))
		if (err == nil) != want {
			t.Errorf("レーン %q: 受けたか %v（欲しいのは %v）", lane, err == nil, want)
		}
	}
}

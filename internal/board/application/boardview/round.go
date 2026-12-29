//declscope:core

package boardview

import (
	"slices"
	"strconv"

	"github.com/sogengineer/improvement-loop-skills/internal/board/domain/wording"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/engine"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/metrics"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/progress"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

const (
	checksPassed  = "passed"
	checksMerging = "merging"
	checksFailed  = "failed"

	runnerStalled = "stalled"
	runnerLimited = "limited"
	runnerWorking = "working"
	runnerIdle    = "idle"

	verdictDefer = "defer"
	enoughPRs    = 3
)

func millis(at domain.Instant) *int64 {
	if at == 0 {
		return nil
	}
	v := int64(at)
	return &v
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func currentRound(p progress.Progress) int {
	for i := 1; i <= p.Rounds(); i++ {
		if !p.Round(i).Closed() {
			return i
		}
	}
	return max(p.Rounds(), 1)
}

func (s folded) roundView() Round {
	r, of := Round{Number: s.round, Phase: "intake"}, s.p.Round(s.round)
	switch {
	case of.Closed():
		r.Phase = "closed"
	case of.Intake():
		r.Phase = "themes"
	default:
		for _, e := range s.snap.Entries {
			if e.Kind() == domain.Issued && e.Lane() == progress.RoundLane(s.round) && e.Run().Step() == domain.StepIntake {
				r.Since = millis(e.At())
			}
		}
	}
	return r
}

func (s folded) runnerState() string {
	switch {
	case engine.Finished(s.snap.Entries):
		return "finished"
	case s.rec.Halted() && s.snap.Held:
		return "stopping"
	case s.rec.Halted():
		return "halted"
	case s.rec.Stall() != "":
		return runnerStalled
	case !s.snap.Held:
		return "down"
	case slices.ContainsFunc(s.all, domain.Lane.Open):
		return runnerWorking
	case slices.ContainsFunc(s.all, func(l domain.Lane) bool {
		return l.State() == domain.UpForReschedule && l.LastEnd() == domain.UsageLimit
	}):
		return runnerLimited
	}
	return runnerIdle
}

func firstWake(lanes []domain.Lane) domain.Instant {
	var first domain.Instant
	for _, l := range lanes {
		if l.State() == domain.UpForReschedule && (first == 0 || l.WakeAt() < first) {
			first = l.WakeAt()
		}
	}
	return first
}

func (s folded) runnerView() Runner {
	r := Runner{State: s.runnerState()}
	for _, l := range s.all {
		if s.snap.Held && l.Open() {
			r.Running++
		}
	}
	signal := s.snap.SignalAt
	if n := len(s.snap.Entries); n > 0 {
		signal = max(signal, s.snap.Entries[n-1].At())
	}
	if s.snap.Held {
		signal = s.now
	}
	r.SignalAt = millis(signal)
	if r.State == runnerLimited {
		r.ResumeAt = millis(firstWake(s.all))
	}
	if r.State == runnerStalled {
		why := wording.Stop(s.rec.Stall(), s.snap.Language)
		r.Why = &why
	}
	r.CanHalt = (r.State == runnerWorking || r.State == runnerIdle) && s.unfinished()
	r.CanResume = engine.AwaitsResume(s.snap.Entries, s.snap.Held)
	return r
}

// WHY: PR を出し切った後の「止める」は、main の取り込みを止めるだけになる
func (s folded) unfinished() bool {
	of := s.p.Round(s.round)
	if !of.Intake() {
		return !of.Closed()
	}
	return slices.ContainsFunc(of.Themes(), func(name string) bool {
		t, _ := s.p.Theme(s.round, name)
		return !t.Closed()
	})
}

func (s folded) steps() []Step {
	out := make([]Step, 0, len(domain.StepIDs()))
	for _, id := range domain.StepIDs() {
		row := Step{ID: string(id), Name: wording.Step(id, s.snap.Language)}
		if m, ok := s.minutes[id]; ok {
			row.Minutes = &m
		}
		out = append(out, row)
	}
	return out
}

func (s folded) figures() Figures {
	f := metrics.Count(s.snap.Entries, s.p, s.round)
	out := Figures{Adopted: f.Adopted(), PRs: f.PRs(), Untouched: f.Untouched(), Tokens: []Tokens{}, Asks: f.Asks(),
		AnswerMinutes: int(f.AnswerWait() / domain.Minute), Restarts: f.Restarts(), Reschedules: f.Reschedules()}
	if f.PRs() >= enoughPRs {
		m := int(f.MedianToPR() / domain.Minute)
		out.MedianMinutes = &m
	}
	sums := map[string]int64{}
	for _, m := range f.Models() {
		sums[wording.Model(m)] += f.Tokens(m)
	}
	for _, name := range wording.Models() {
		if f.PRs() > 0 && sums[name] > 0 {
			out.Tokens = append(out.Tokens, Tokens{Model: wording.ModelName(name, s.snap.Language), PerPR: sums[name] / int64(f.PRs())})
		}
	}
	return out
}

func (s folded) deferred() []Deferred {
	out := []Deferred{}
	for _, e := range s.snap.Entries {
		if e.Kind() != domain.RunEnded || e.Round() != s.round || e.Run().Step() != domain.StepIntake || e.Decision() != domain.GatePass {
			continue
		}
		r, ok := result.Decode(e.StepResult())
		if !ok || r.Intake == nil {
			continue
		}
		out = out[:0]
		for _, q := range r.Intake.Requests {
			if q.Verdict != verdictDefer {
				continue
			}
			l := s.snap.Language
			d := Deferred{Title: wording.Clean(q.Title, l), Reconsider: wording.NoReconsider.In(l)}
			if q.ReconsiderWhen != "" {
				d.Reconsider = wording.Clean(q.ReconsiderWhen, l)
			}
			out = append(out, d)
		}
	}
	return out
}

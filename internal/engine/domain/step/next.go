//declscope:core

package step

import (
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/progress"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

type Lanes func(lane string) (free, escalated bool)

// WHY: 走っている・時刻まで待つ・エスカレーション済みはレーンの畳みが持つので、ここには足さない
type State string

const (
	StateReady   State = "ready"
	StateAsking  State = "asking"
	StateBlocked State = "blocked"
	StateStopped State = "stopped"
	StateClosed  State = "closed"
)

type Start struct {
	lane  string
	round int
	run   domain.Run
}

func (s Start) Lane() string    { return s.lane }
func (s Start) Round() int      { return s.round }
func (s Start) Run() domain.Run { return s.run }

type Status struct {
	lane  string
	state State
	start Start
}

func (s Status) Lane() string { return s.lane }
func (s Status) State() State { return s.state }
func (s Status) Start() Start { return s.start }

// WHY: 周が閉じた後も開いた PR には取り込みが要るので、全周が閉じても取り込みは出し続ける
func Survey(p progress.Progress, _ Lanes) []Status {
	n := 0
	for i := 1; i <= p.Rounds(); i++ {
		if !p.Round(i).Closed() {
			n = i
			break
		}
	}
	var out []Status
	last := n
	if n == 0 {
		last = p.Rounds()
	} else {
		out = surveyOpenRound(p, p.Round(n))
	}
	for i := 1; i <= last; i++ {
		for _, name := range p.Round(i).Themes() {
			t, _ := p.Theme(i, name)
			if m, ok := t.NextMerge(p.Main(), p.Pulled(t.Lane())); ok {
				out = append(out, surveyMerge(p, t, m))
			}
		}
	}
	return out
}

func surveyOpenRound(p progress.Progress, round progress.Round) []Status {
	out := make([]Status, 0, len(round.Themes())+1)
	settled := true
	for _, name := range round.Themes() {
		t, _ := p.Theme(round.Number(), name)
		out = append(out, surveyTheme(p, t)...)
		settled = settled && t.Closed()
	}
	return append(out, surveyRound(p, round, settled))
}

func surveyMerge(p progress.Progress, t progress.Theme, m progress.Merge) Status {
	l := p.Lane(progress.SliceLane(t.Round(), t.Name(), m.ID()))
	target := domain.NewTarget(t.Name(), m.ID())
	switch {
	case l.Closed():
		return Status{lane: l.Name(), state: StateClosed}
	case l.Asking():
		return Status{lane: l.Name(), state: StateAsking}
	case m.Fix():
		return ready(l, t.Round(), domain.StepImplement, target)
	case m.TreeChanged():
		return ready(l, t.Round(), domain.StepCheck, target)
	}
	return ready(l, t.Round(), domain.StepPublish, target)
}

func Next(p progress.Progress, lanes Lanes) []Start {
	var out []Start
	for _, s := range Survey(p, lanes) {
		if free, _ := lanes(s.lane); s.state == StateReady && free {
			out = append(out, s.start)
		}
	}
	return out
}

func surveyRound(p progress.Progress, r progress.Round, settled bool) Status {
	name := progress.RoundLane(r.Number())
	l := p.Lane(name)
	switch {
	case l.Closed():
		return Status{lane: name, state: StateClosed}
	case l.Asking():
		return Status{lane: name, state: StateAsking}
	case !r.Intake():
		return ready(l, r.Number(), domain.StepIntake, domain.NewTarget("", ""))
	case settled:
		return ready(l, r.Number(), domain.StepRetro, domain.NewTarget("", ""))
	}
	return Status{lane: name, state: StateBlocked}
}

func surveyTheme(p progress.Progress, t progress.Theme) []Status {
	l := p.Lane(t.Lane())
	if t.Closed() || l.Closed() {
		return []Status{{lane: t.Lane(), state: StateClosed}}
	}
	var out []Status
	waiting := len(t.Slices()) == 0
	for _, s := range t.Slices() {
		st := surveySlice(p, t, s)
		waiting = waiting || st.state != StateClosed
		out = append(out, st)
	}
	n := t.Round()
	var mine Status
	switch {
	case l.Asking():
		mine = Status{lane: t.Lane(), state: StateAsking}
	case !t.Designed() && anySliceRunning(p, t):
		mine = Status{lane: t.Lane(), state: StateBlocked}
	case !t.Designed():
		mine = ready(l, n, domain.StepDesign, domain.NewTarget(t.Name(), ""))
	case waiting:
		mine = Status{lane: t.Lane(), state: StateBlocked}
	case t.Fix() != "" || t.Steered():
		mine = ready(l, n, domain.StepImplement, domain.NewTarget(t.Name(), ""))
	case t.TreeChanged():
		mine = ready(l, n, domain.StepCheck, domain.NewTarget(t.Name(), ""))
	default:
		mine = ready(l, n, nextAfterCheck(t), domain.NewTarget(t.Name(), ""))
	}
	return append([]Status{mine}, out...)
}

// WHY: 終わりを待たずに設計をやり直すと、その申告が設計に届かず、古い宣言で直した変更がテーマに残る
func anySliceRunning(p progress.Progress, t progress.Theme) bool {
	for _, s := range t.Slices() {
		if p.Lane(progress.SliceLane(t.Round(), t.Name(), s.ID())).Running() {
			return true
		}
	}
	return false
}

func nextAfterCheck(t progress.Theme) domain.StepID {
	for _, s := range []domain.StepID{domain.StepReview, domain.StepAccept} {
		if !t.Passed(s) {
			return s
		}
	}
	return domain.StepPublish
}

func surveySlice(p progress.Progress, t progress.Theme, s progress.Slice) Status {
	name := progress.SliceLane(t.Round(), t.Name(), s.ID())
	l := p.Lane(name)
	switch {
	case t.SliceDone(s.ID()) || l.Closed():
		return Status{lane: name, state: StateClosed}
	case l.Asking():
		return Status{lane: name, state: StateAsking}
	case !t.Designed():
		return Status{lane: name, state: StateBlocked}
	}
	for _, need := range s.Needs() {
		if !t.SliceDone(need) {
			return Status{lane: name, state: StateBlocked}
		}
	}
	return ready(l, t.Round(), domain.StepImplement, domain.NewTarget(t.Name(), s.ID()))
}

// WHY: ランナーは同じ数えでエスカレーションにするので、ここだけ数え方を変えると黙って止まる
func ready(l progress.Lane, round int, step domain.StepID, target domain.Target) Status {
	attempt, tries := l.Attempts(step)+1, rowOf(step).Tries()
	if step == domain.StepImplement && domain.ThemeMainLane(l.Name()) {
		tries = domain.ThemeMainImplementTries
	}
	if attempt > tries {
		return Status{lane: l.Name(), state: StateStopped}
	}
	return Status{lane: l.Name(), state: StateReady, start: Start{lane: l.Name(), round: round, run: domain.NewRun(step, target, attempt)}}
}

func rowOf(id domain.StepID) Row {
	for _, r := range Table() {
		if r.ID() == id {
			return r
		}
	}
	return Row{}
}

func ChecksMain(id domain.StepID, slice string) bool {
	return id == domain.StepIntake || (id == domain.StepImplement && slice != "" && !progress.IsMainID(slice))
}

//go:build unix

//declscope:namespace standin

package scenario

import (
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/step"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

type standinLane struct {
	name      string
	open      bool
	token     int64
	issued    domain.Entry
	closed    bool
	escalated bool
	asked     bool
	attempts  int
	wakeAt    domain.Instant
	lastEnd   *domain.Entry
	passed    map[domain.StepID]bool
	ends      []domain.Entry
}

type standinFold struct {
	lanes         map[string]*standinLane
	halted        bool
	loopEscalated bool
	maxToken      int64
	started       bool
}

func standinFoldOf(entries []domain.Entry) standinFold {
	f := standinFold{lanes: map[string]*standinLane{}}
	for _, e := range entries {
		f.maxToken = max(f.maxToken, e.Token())
		switch e.Kind() {
		case domain.LoopStarted:
			f.started = true
		case domain.Booted:
			f.halted = false
			if e.Resume() {
				f.loopEscalated = false
			}
		case domain.InstructionKind:
			f.instruct(e)
		case domain.EscalatedKind:
			if e.Lane() == "" {
				f.loopEscalated = f.loopEscalated || e.Cause() == domain.PreflightDenied
				continue
			}
			f.lane(e.Lane()).escalated = true
		default:
			f.lane(e.Lane()).apply(e)
		}
	}
	return f
}

func (f *standinFold) instruct(e domain.Entry) {
	switch e.Instruction() {
	case domain.Halt:
		f.halted = true
	case domain.Retry:
		l := f.lane(e.Lane())
		l.escalated, l.attempts = false, 0
	case domain.Abandon:
		l := f.lane(e.Lane())
		l.closed, l.escalated = true, false
	}
}

func (f *standinFold) lane(name string) *standinLane {
	if f.lanes[name] == nil {
		f.lanes[name] = &standinLane{name: name, passed: map[domain.StepID]bool{}}
	}
	return f.lanes[name]
}

func (l *standinLane) apply(e domain.Entry) {
	switch e.Kind() {
	case domain.Issued:
		l.open, l.token, l.issued = true, e.Token(), e
	case domain.Answered:
		l.asked = false
	case domain.Woke:
		l.wakeAt = 0
	case domain.RunEnded:
		if e.Token() != l.token {
			return
		}
		l.open = false
		end := e
		l.lastEnd = &end
		l.ends = append(l.ends, e)
		switch e.Outcome() {
		case domain.Progressed:
			l.attempts = 0
			if e.Decision() == domain.GatePass {
				l.passed[e.Run().Step()] = true
			}
			l.closed = l.closed || e.Closes()
		case domain.Asked:
			l.asked = true
		case domain.Deferred:
			l.wakeAt = e.WakeAt()
		case domain.Reaped:
			l.attempts++
		}
	}
}

//declscope:shared
func standinLaneStates(entries []domain.Entry) map[string]string {
	f := standinFoldOf(entries)
	now := standinNow()
	out := map[string]string{}
	for name, l := range f.lanes {
		if name == "" {
			continue
		}
		switch {
		case l.closed:
			out[name] = "closed"
		case l.escalated:
			out[name] = "escalated"
		case l.open:
			out[name] = "running"
		case l.asked:
			out[name] = "awaiting_answer"
		case l.wakeAt > now:
			out[name] = "up_for_reschedule"
		default:
			out[name] = "pending"
		}
	}
	return out
}

func standinEscalation(l *standinLane) (domain.EscalationCause, bool) {
	if l.closed || l.escalated || l.lastEnd == nil {
		return "", false
	}
	if n := len(l.ends); n >= 2 {
		a, b := l.ends[n-2], l.ends[n-1]
		if a.Reason() == domain.PermissionDenied && b.Reason() == domain.PermissionDenied && a.Note() == b.Note() {
			return domain.RepeatedDenial, true
		}
	}
	for _, row := range step.Table() {
		if row.ID() == l.lastEnd.Run().Step() && l.attempts >= row.Tries() {
			return domain.LimitReached, true
		}
	}
	return "", false
}

package domain

import (
	"maps"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

type Lane struct {
	name        string
	state       LaneState
	token       int64
	open        bool
	group       Group
	tries       map[StepID]int
	total       int
	rescheduled int
	done        int
	answers     map[StepID]bool
	asked       StepID
	run         Run
	model       string
	seat        string
	round       int
	leaseUntil  Instant
	wakeAt      Instant
	dirs        []string
	lastEnd     Reason
	lastNote    string
	cause       EscalationCause
	issuedAt    Instant
	ranFor      Span
	tokens      int64
	waited      Span
	denial      string
	sameDenial  int
	steered     bool
}

func NewLane(name string) Lane {
	return Lane{name: name, state: Pending}
}

func (l Lane) Name() string     { return l.name }
func (l Lane) State() LaneState { return l.state }
func (l Lane) Token() int64     { return l.token }
func (l Lane) Open() bool       { return l.open }
func (l Lane) Group() Group     { return l.group }

func (l Lane) Tries() int { return l.tries[l.run.Step()] }

func (l Lane) TriesAt(step StepID) int { return l.tries[step] }

func (l Lane) Total() int       { return l.total }
func (l Lane) Rescheduled() int { return l.rescheduled }
func (l Lane) Done() int        { return l.done }

func (l Lane) Answer() bool { return len(l.answers) > 0 }

func (l Lane) Run() Run { return l.run }

// WHY: 「実行の終わり」にトークンを持ちモデル名の無い行は、読めない行として寄せられる
func (l Lane) Model() string { return l.model }

func (l Lane) Seat() string { return l.seat }

func (l Lane) Round() int          { return l.round }
func (l Lane) Theme() string       { return l.run.Target().Theme() }
func (l Lane) LeaseUntil() Instant { return l.leaseUntil }
func (l Lane) WakeAt() Instant     { return l.wakeAt }
func (l Lane) Dirs() []string      { return append([]string(nil), l.dirs...) }

func (l Lane) LastEnd() Reason  { return l.lastEnd }
func (l Lane) LastNote() string { return l.lastNote }

func (l Lane) Cause() EscalationCause { return l.cause }

func (l Lane) RanFor() Span  { return l.ranFor }
func (l Lane) Tokens() int64 { return l.tokens }
func (l Lane) Waited() Span  { return l.waited }

func (l Lane) SameDenial() int { return l.sameDenial }

func (l Lane) Settled() bool {
	return l.state == Closed || l.state == Escalated || l.state == AwaitingAnswer
}

// WHY: instruct の条件とずれると、Board に押しても通らないボタンが出る
func (l Lane) Instructions() []Instruction {
	var can []Instruction
	if l.state == Escalated {
		can = append(can, Retry)
	}
	if (l.state == Escalated || l.state == AwaitingAnswer) && l.Theme() != "" {
		can = append(can, Abandon)
	}
	return can
}

func (l Lane) Shut() Lane {
	l.state = Closed
	return l
}

func (l Lane) LeaseExpired(now Instant) bool {
	return l.open && !now.Before(l.leaseUntil)
}

func (l Lane) WakeDue(now Instant) bool {
	return l.state == UpForReschedule && !now.Before(l.wakeAt)
}

func (l Lane) Apply(e Entry) (Lane, error) {
	switch e.Kind() {
	case Issued:
		return l.issue(e)
	case Spawned:
		return l.spawn(e)
	case RunEnded:
		return l.end(e)
	case CheckRan:
		if !l.fenced(e) {
			return l, refused(e, message.New("開いている今の番号でない（古いフェンシングトークン）", "this is not the open current number (stale fencing token)"))
		}
		return l, nil
	case EscalatedKind:
		if e.Cause() == "" {
			return l, refused(e, message.New("エスカレーションの訳が無い", "the escalation has no cause"))
		}
		next, err := l.move(e, Escalated, Pending, UpForReschedule)
		if err == nil {
			next.cause = e.Cause()
		}
		return next, err
	case Woke:
		return l.move(e, Pending, UpForReschedule)
	case Answered:
		next, err := l.move(e, Pending, AwaitingAnswer)
		if err == nil {
			next.answers = map[StepID]bool{l.asked: true}
			maps.Copy(next.answers, l.answers)
		}
		return next, err
	case InstructionKind:
		return l.instruct(e)
	case Steered:
		if ThemeOf(l.name) != l.name || l.state == Closed || l.open && l.run.Step() == StepPublish {
			return l, refused(e, message.New("テーマのレーンでないか、閉じているか、公開が走っている", "the lane is not a theme lane, is closed, or is publishing"))
		}
		l.steered = true
		return l, nil
	}
	return l, refused(e, message.New("レーンに当たらない記録の行の種類", "this kind of record line does not apply to a lane"))
}

func (l Lane) issue(e Entry) (Lane, error) {
	if l.state != Pending || e.Token() != l.token+1 {
		return l, refused(e, message.New("待ちでないか、番号が1つ増えていない", "the lane is not pending, or the number did not go up by one"))
	}
	// WHY: 券を作った後に届いた指定を見ずに公開すると、指定を満たさない PR が出る
	if l.steered && e.Run().Step() == StepPublish {
		return l, refused(e, message.New("まだ取り込んでいない追加の指定がある", "there is steering that has not been taken in yet"))
	}
	l.steered = false
	l.state, l.token, l.open, l.group, l.total = Running, e.Token(), true, Group{}, l.total+1
	l.run, l.model, l.seat, l.round, l.leaseUntil, l.dirs, l.cause, l.issuedAt = e.Run(), e.Model(), e.Seat(), e.Round(), e.LeaseUntil(), e.Dirs(), "", e.At()
	return l, nil
}

func (l Lane) spawn(e Entry) (Lane, error) {
	if !l.fenced(e) || l.group.Pgid() != 0 || e.Group().Pgid() == 0 {
		return l, refused(e, message.New("開いている今の番号でないか、組の番号を2度記録した", "this is not the open current number, or the process group was recorded twice"))
	}
	l.group = e.Group()
	return l, nil
}

func (l Lane) end(e Entry) (Lane, error) {
	if !l.fenced(e) {
		return l, refused(e, message.New("開いている今の番号でない（古いフェンシングトークン）", "this is not the open current number (stale fencing token)"))
	}
	l.open, l.group, l.leaseUntil, l.lastEnd, l.lastNote = false, Group{}, Instant(0), e.Reason(), e.Note()
	l.ranFor, l.tokens = l.ranFor+e.At().Since(l.issuedAt), l.tokens+laneTokens(e.Usage())
	step := e.Run().Step()
	switch e.Outcome() {
	case Progressed:
		l.state, l.done, l.tries, l.rescheduled, l.waited = Pending, l.done+1, l.triesWithout(step), 0, 0
		l.denial, l.sameDenial = "", 0
		if l.answers[step] {
			l.answers = maps.Clone(l.answers)
			delete(l.answers, step)
		}
		if e.Closes() {
			l.state = Closed
		}
	case Asked:
		l.state, l.asked = AwaitingAnswer, step
		if e.NotStarted() {
			l.total--
		}
	case Deferred:
		l.state, l.rescheduled, l.total, l.wakeAt = UpForReschedule, l.rescheduled+1, l.total-1, e.WakeAt()
		l.waited += e.WakeAt().Since(e.At())
	case Reaped:
		l.state, l.tries = Pending, l.triesWithout("")
		if !e.MovedTree() {
			l.tries[step]++
		}
		l.countDenial(e)
		if e.Occupied() {
			l.state, l.cause = Escalated, Occupied
		}
	default:
		return l, refused(e, message.New("知らない実行の終わり方", "unknown run outcome"))
	}
	return l, nil
}

func (l *Lane) countDenial(e Entry) {
	switch {
	case e.Reason() != PermissionDenied:
	case e.Note() == l.denial:
		l.sameDenial++
	default:
		l.denial, l.sameDenial = e.Note(), 1
	}
}

func (l Lane) move(e Entry, to LaneState, from ...LaneState) (Lane, error) {
	for _, s := range from {
		if l.state == s {
			l.state = to
			if to != Escalated {
				l.cause = ""
			}
			return l, nil
		}
	}
	return l, refused(e, message.New("今の状態からは移れない", "the lane cannot move from its current state"))
}

func (l Lane) instruct(e Entry) (Lane, error) {
	switch e.Instruction() {
	case Retry:
		next, err := l.move(e, Pending, Escalated)
		if err == nil {
			next.tries, next.total, next.rescheduled, next.ranFor, next.tokens, next.waited = nil, 0, 0, 0, 0, 0
			next.denial, next.sameDenial = "", 0
		}
		return next, err
	case Abandon:
		if l.Theme() == "" {
			return l, refused(e, message.New("周のステップのレーンはやめられない", "a lane for a step of the round cannot be abandoned"))
		}
		return l.move(e, Closed, Escalated, AwaitingAnswer)
	}
	return l, refused(e, message.New("レーンに当てる指示でない", "this instruction does not apply to a lane"))
}

// WHY: 数えの写し（Lane は値で渡すので、map を共有しない）。step の数えは外す
func (l Lane) triesWithout(step StepID) map[StepID]int {
	out := make(map[StepID]int, len(l.tries))
	for k, v := range l.tries {
		if k != step && v > 0 {
			out[k] = v
		}
	}
	return out
}

func (l Lane) fenced(e Entry) bool {
	return l.open && e.Token() == l.token
}

func laneTokens(u Usage) int64 {
	return u.Input() + u.Output() + u.Cache()
}

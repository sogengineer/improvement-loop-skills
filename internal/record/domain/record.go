package domain

import (
	"slices"
	"sort"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

type Record struct {
	lanes       map[string]Lane
	halted      bool
	unreadable  int
	stall       EscalationCause
	stallReason Reason
	stallNote   string
	boots       []Instant
	escalations []recordEscalation
	denied      []string
	uses        map[string]ThemeUse
	closed      map[string]bool
}

// WHY: 密度の数えは recordKept で頭打ちになるので、密度の上限をそれ以上にすると当たらない
type recordEscalation struct {
	at     Instant
	reason Reason
}

const recordKept = 64

func NewRecord() Record {
	return Record{lanes: map[string]Lane{}, uses: map[string]ThemeUse{}, closed: map[string]bool{}}
}

// WHY: 閉じたテーマの下のレーンを待ちで返すと、閉じた後にも起こせてしまう
func (r Record) Lane(name string) Lane {
	if l, ok := r.lanes[name]; ok {
		return l
	}
	l := NewLane(name)
	if r.ThemeClosed(name) && !ThemeMainLane(name) {
		return l.Shut()
	}
	return l
}

func (r Record) Names() []string {
	names := make([]string, 0, len(r.lanes))
	for name := range r.lanes {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func (r Record) Halted() bool {
	return r.halted
}

func (r Record) UnreadableLines() int {
	return r.unreadable
}

func (r Record) Stall() EscalationCause {
	return r.stall
}

func (r Record) StallReason() Reason {
	return r.stallReason
}

func (r Record) BootStall() bool {
	return r.stall == RestartBurst && r.stallReason == ""
}

func (r Record) StallNote() string {
	return r.stallNote
}

// WHY: 事前点検はこの文を操作として空打ちするので、権限の断りでない note を混ぜない
func (r Record) DeniedOperations() []string {
	return append([]string(nil), r.denied...)
}

func (r Record) RestartBurst(now Instant, d Density) bool {
	return d.Exceeded(now, r.boots)
}

func (r Record) EscalationBurst(now Instant, d Density) (Reason, bool) {
	by := map[Reason][]Instant{}
	for _, e := range r.escalations {
		by[e.reason] = append(by[e.reason], e.at)
	}
	var found Reason
	best := 0
	for reason, at := range by {
		if !d.Exceeded(now, at) {
			continue
		}
		if n := d.Count(now, at); n > best || (n == best && reason < found) {
			found, best = reason, n
		}
	}
	return found, best > 0
}

// WHY: 受け付けない行は記録を変えずに誤りを返す。記録の口はこれで確かめてから書くので、古いフェンシングトークンの行は記録に入らない（仕様の Fenced）
func (r Record) Apply(e Entry) (Record, error) {
	if e.Lane() == "" {
		return r.applyLoop(e)
	}
	if e.Kind() == Issued && (r.halted || r.stall != "") {
		return r, refused(e, message.New("ループを止めている・ループ全体のエスカレーションの間は新しく起こさない", "nothing new is started while the loop is halted or a loop-wide escalation is open"))
	}
	current := r.Lane(e.Lane())
	if current.State() == Closed {
		return r, refused(e, message.New("閉じたレーンは変えない", "a closed lane cannot be changed"))
	}
	lane, err := current.Apply(e)
	if err != nil {
		return r, err
	}
	next := r.copied()
	next.lanes[e.Lane()] = lane
	next.recordCountUse(e, current, lane)
	next.recordCloseFamily(e, current, lane)
	if lane.State() == Escalated && current.State() != Escalated {
		next.escalations = recordEscalated(next.escalations, e, lane)
	}
	if e.Kind() == RunEnded && e.Reason() == PermissionDenied {
		next.denied = recordDenied(next.denied, e.Note())
	}
	return next, nil
}

// WHY: 終了理由の無い物を数えると、理由の違うエスカレーションが同じ理由の続きになる
func recordEscalated(list []recordEscalation, e Entry, lane Lane) []recordEscalation {
	reason := lane.LastEnd()
	if reason == "" {
		reason = e.Reason()
	}
	if reason == "" {
		return list
	}
	return recordKeep(append(list, recordEscalation{at: e.At(), reason: reason}))
}

func (r Record) applyLoop(e Entry) (Record, error) {
	next := r.copied()
	switch e.Kind() {
	case LoopStarted, Answered:
		return r, nil
	case Booted:
		if e.Resume() {
			next.resume()
		}
		next.boots = recordKeep(append(next.boots, e.At()))
		return next, nil
	case EscalatedKind:
		return r.escalateLoop(e)
	case InstructionKind:
		if e.Instruction() != Halt {
			return r, refused(e, message.New("ループ全体に当てる指示でない", "this instruction does not apply to the whole loop"))
		}
		next.halted = true
		return next, nil
	}
	return r, refused(e, message.New("レーンの名が無い", "the lane name is missing"))
}

// WHY: 読めない行の件でループ全体を止めると、寄せて進めるのに新しく起こせなくなる
func (r Record) escalateLoop(e Entry) (Record, error) {
	next := r.copied()
	switch {
	case e.Cause() == UnreadableLines:
		next.unreadable += e.Count()
	case r.stall != "" || e.Cause() == "":
		return r, refused(e, message.New("ループ全体のエスカレーションはもう出ている", "a loop-wide escalation is already open"))
	default:
		next.stall, next.stallReason, next.stallNote = e.Cause(), e.Reason(), e.Note()
	}
	return next, nil
}

// WHY: 人の再開で密度の数えを残すと、窓の中の古い数えで次の回りにまた止まる
func (r *Record) resume() {
	if r.stall == PreflightDenied {
		r.denied = nil
	}
	r.halted, r.stall, r.stallReason, r.stallNote, r.boots, r.escalations = false, "", "", "", nil, nil
}

func recordDenied(list []string, note string) []string {
	for _, text := range strings.Split(note, "\n") {
		if text = strings.TrimSpace(text); text != "" && !slices.Contains(list, text) {
			list = append(list, text)
		}
	}
	return recordKeep(list)
}

func recordKeep[T any](list []T) []T {
	if len(list) > recordKept {
		return list[len(list)-recordKept:]
	}
	return list
}

func (r Record) copied() Record {
	next := r
	next.lanes = make(map[string]Lane, len(r.lanes))
	for k, v := range r.lanes {
		next.lanes[k] = v
	}
	next.boots = append([]Instant(nil), r.boots...)
	next.escalations = append([]recordEscalation(nil), r.escalations...)
	next.denied = append([]string(nil), r.denied...)
	next.uses = make(map[string]ThemeUse, len(r.uses))
	for k, v := range r.uses {
		next.uses[k] = v
	}
	next.closed = make(map[string]bool, len(r.closed))
	for k, v := range r.closed {
		next.closed[k] = v
	}
	return next
}

func FoldRecord(entries []Entry) (Record, []int) {
	rec := NewRecord()
	var refusedAt []int
	for i, e := range entries {
		next, err := rec.Apply(e)
		if err != nil {
			refusedAt = append(refusedAt, i)
			continue
		}
		rec = next
	}
	return rec, refusedAt
}

func (r Record) ThemeUse(lane string) ThemeUse {
	theme := ThemeOf(lane)
	if theme == "" {
		l := r.Lane(lane)
		return NewThemeUse(l.Total(), l.RanFor(), l.Tokens())
	}
	return r.uses[theme]
}

func (r Record) ThemeClosed(lane string) bool {
	return r.closed[ThemeOf(lane)]
}

func (r Record) recordCountUse(e Entry, before, after Lane) {
	theme := ThemeOf(e.Lane())
	if theme == "" {
		return
	}
	u := r.uses[theme]
	switch {
	case e.Kind() == Issued:
		u = NewThemeUse(u.Tries()+1, u.RanFor(), u.Tokens())
	case e.Kind() == RunEnded:
		tries := u.Tries()
		if e.Outcome() == Deferred || e.NotStarted() {
			tries--
		}
		u = NewThemeUse(tries, u.RanFor()+after.RanFor()-before.RanFor(), u.Tokens()+after.Tokens()-before.Tokens())
	case e.Kind() == InstructionKind && e.Instruction() == Retry:
		u = ThemeUse{}
	}
	r.uses[theme] = u
}

// WHY: 下のレーンを閉じ残すと、ランナーには待ちに見えたまま誰も閉じない
func (r Record) recordCloseFamily(e Entry, before, after Lane) {
	theme := ThemeOf(e.Lane())
	if theme == "" || ThemeMainLane(e.Lane()) {
		return
	}
	themeLane := e.Lane() == theme
	abandoned := e.Kind() == InstructionKind && e.Instruction() == Abandon
	if !r.closed[theme] && after.State() == Closed && before.State() != Closed && (themeLane || abandoned) {
		r.closed[theme] = true
		for name, l := range r.lanes {
			if ThemeOf(name) == theme && !ThemeMainLane(name) && !l.Open() && l.State() != Closed {
				r.lanes[name] = l.Shut()
			}
		}
	}
	if r.closed[theme] && !after.Open() && after.State() != Closed {
		r.lanes[e.Lane()] = after.Shut()
	}
}

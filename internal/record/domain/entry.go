package domain

import "github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"

type Entry struct {
	kind          EntryKind
	stamp         Stamp
	run           Run
	engineVersion string
	configDigest  string
	rounds        int
	resume        bool
	leaseUntil    Instant
	model         string
	seat          string
	cwd           string
	dirs          []string
	group         Group
	outcome       Outcome
	reason        Reason
	decision      GateDecision
	closes        bool
	stepResult    string
	usage         Usage
	wakeAt        Instant
	occupied      bool
	check         string
	tree          string
	passed        bool
	took          Span
	fullRunReason string
	answer        string
	cause         EscalationCause
	count         int
	instruction   Instruction
	note          string
}

// WHY: 起動の行に無いと、追加の指定を知らない版のランナーと見分けられず、送った指定が黙って消える
const entryBootedVersion = "go-2.1"

func NewLoopStartedEntry(at Instant, engineVersion, configDigest string, rounds int) Entry {
	return Entry{kind: LoopStarted, stamp: NewStamp(at, 0, "", 0), engineVersion: engineVersion, configDigest: configDigest, rounds: rounds}
}

func NewBootedEntry(at Instant, resume bool) Entry {
	return Entry{kind: Booted, stamp: NewStamp(at, 0, "", 0), engineVersion: entryBootedVersion, resume: resume}
}

func NewIssuedEntry(stamp Stamp, run Run, leaseUntil Instant) Entry {
	return Entry{kind: Issued, stamp: stamp, run: run, leaseUntil: leaseUntil}
}

func NewSpawnedEntry(stamp Stamp, group Group) Entry {
	return Entry{kind: Spawned, stamp: stamp, group: group}
}

func NewJudgedEntry(stamp Stamp, run Run, decision GateDecision, closes bool, stepResult string) (Entry, error) {
	outcome, ok := decision.Outcome()
	if !ok {
		return Entry{}, message.Errorf("知らない通過判定の値 %q", "unknown gate decision %q", decision)
	}
	closes = decision == GateAbandon || (decision == GatePass && closes)
	return Entry{kind: RunEnded, stamp: stamp, run: run, outcome: outcome, reason: ReplyRecorded, decision: decision, closes: closes,
		stepResult: stepResult}, nil
}

func NewDeferredEntry(stamp Stamp, run Run, reason Reason, wakeAt Instant) Entry {
	return Entry{kind: RunEnded, stamp: stamp, run: run, outcome: Deferred, reason: reason, wakeAt: wakeAt}
}

func NewReapedEntry(stamp Stamp, run Run, reason Reason, occupied bool) Entry {
	return Entry{kind: RunEnded, stamp: stamp, run: run, outcome: Reaped, reason: reason, occupied: occupied}
}

func NewCheckRanEntry(stamp Stamp, check, tree string, passed bool, took Span, fullRunReason string) Entry {
	return Entry{kind: CheckRan, stamp: stamp, check: check, tree: tree, passed: passed, took: took, fullRunReason: fullRunReason}
}

func NewAnsweredEntry(stamp Stamp, answer string) Entry {
	return Entry{kind: Answered, stamp: stamp, answer: answer}
}

func NewEscalatedEntry(stamp Stamp, cause EscalationCause, reason Reason, count int) Entry {
	return Entry{kind: EscalatedKind, stamp: stamp, cause: cause, reason: reason, count: count}
}

func NewInstructionEntry(stamp Stamp, instruction Instruction) Entry {
	return Entry{kind: InstructionKind, stamp: stamp, instruction: instruction}
}

func NewWokeEntry(stamp Stamp) Entry {
	return Entry{kind: Woke, stamp: stamp}
}

func NewSteeredEntry(stamp Stamp, text string) Entry {
	return Entry{kind: Steered, stamp: stamp, note: text}
}

func (e Entry) WithEngineVersion(version string) Entry {
	e.engineVersion = version
	return e
}

func (e Entry) WithSeat(model, seat string) Entry {
	e.model, e.seat = model, seat
	return e
}

func (e Entry) WithPlace(cwd string, dirs []string) Entry {
	e.cwd, e.dirs = cwd, append([]string(nil), dirs...)
	return e
}

func (e Entry) WithUsage(usage Usage) Entry {
	e.usage = usage
	return e
}

// WHY: main の取り込みで木が変わった「やり直す」を試行に数えると、取り込みだけで上限に当たる
func (e Entry) WithMovedTree(tree string) Entry {
	if e.kind == RunEnded && e.decision == GateRedo {
		e.tree = tree
	}
	return e
}

func (e Entry) MovedTree() bool { return e.kind == RunEnded && e.decision == GateRedo && e.tree != "" }

func (e Entry) NotStarted() bool {
	return e.kind == RunEnded && e.outcome == Asked && e.usage.Missing() == NotStartedUsage
}

func (e Entry) WithNote(note string) Entry {
	e.note = note
	return e
}

func (e Entry) Kind() EntryKind          { return e.kind }
func (e Entry) At() Instant              { return e.stamp.At() }
func (e Entry) Round() int               { return e.stamp.Round() }
func (e Entry) Lane() string             { return e.stamp.Lane() }
func (e Entry) Token() int64             { return e.stamp.Token() }
func (e Entry) Run() Run                 { return e.run }
func (e Entry) EngineVersion() string    { return e.engineVersion }
func (e Entry) ConfigDigest() string     { return e.configDigest }
func (e Entry) Rounds() int              { return e.rounds }
func (e Entry) Resume() bool             { return e.resume }
func (e Entry) LeaseUntil() Instant      { return e.leaseUntil }
func (e Entry) Model() string            { return e.model }
func (e Entry) Seat() string             { return e.seat }
func (e Entry) Cwd() string              { return e.cwd }
func (e Entry) Dirs() []string           { return append([]string(nil), e.dirs...) }
func (e Entry) Group() Group             { return e.group }
func (e Entry) Outcome() Outcome         { return e.outcome }
func (e Entry) Reason() Reason           { return e.reason }
func (e Entry) Decision() GateDecision   { return e.decision }
func (e Entry) Closes() bool             { return e.closes }
func (e Entry) StepResult() string       { return e.stepResult }
func (e Entry) Usage() Usage             { return e.usage }
func (e Entry) WakeAt() Instant          { return e.wakeAt }
func (e Entry) Occupied() bool           { return e.occupied }
func (e Entry) Check() string            { return e.check }
func (e Entry) Tree() string             { return e.tree }
func (e Entry) Passed() bool             { return e.passed }
func (e Entry) Took() Span               { return e.took }
func (e Entry) FullRunReason() string    { return e.fullRunReason }
func (e Entry) Answer() string           { return e.answer }
func (e Entry) Cause() EscalationCause   { return e.cause }
func (e Entry) Count() int               { return e.count }
func (e Entry) Instruction() Instruction { return e.instruction }
func (e Entry) Note() string             { return e.note }

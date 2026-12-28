//declscope:core

package domain

type EntryKind string

const (
	LoopStarted     EntryKind = "loop_started"
	Booted          EntryKind = "booted"
	Issued          EntryKind = "issued"
	Spawned         EntryKind = "spawned"
	RunEnded        EntryKind = "run_ended"
	CheckRan        EntryKind = "check_ran"
	Answered        EntryKind = "answered"
	EscalatedKind   EntryKind = "escalated"
	InstructionKind EntryKind = "instruction"
	Woke            EntryKind = "woke"
	Steered         EntryKind = "steered"
)

func EntryKinds() []EntryKind {
	return []EntryKind{LoopStarted, Booted, Issued, Spawned, RunEnded, CheckRan, Answered, EscalatedKind, InstructionKind, Woke, Steered}
}

type StepID string

const (
	StepIntake    StepID = "intake"
	StepDesign    StepID = "design"
	StepImplement StepID = "implement"
	StepCheck     StepID = "check"
	StepReview    StepID = "review"
	StepAccept    StepID = "accept"
	StepPublish   StepID = "publish"
	StepRetro     StepID = "retro"
)

func StepIDs() []StepID {
	return []StepID{StepIntake, StepDesign, StepImplement, StepCheck, StepReview, StepAccept, StepPublish, StepRetro}
}

type Outcome string

const (
	Progressed Outcome = "progressed"
	Asked      Outcome = "asked"
	Deferred   Outcome = "deferred"
	Reaped     Outcome = "reaped"
)

func Outcomes() []Outcome {
	return []Outcome{Progressed, Asked, Deferred, Reaped}
}

type GateDecision string

const (
	GatePass    GateDecision = "pass"
	GateRedo    GateDecision = "redo"
	GateBack    GateDecision = "back"
	GateAsk     GateDecision = "ask"
	GateAbandon GateDecision = "abandon"
)

func GateDecisions() []GateDecision {
	return []GateDecision{GatePass, GateRedo, GateBack, GateAsk, GateAbandon}
}

// WHY: 「やり直す」「戻す」を進みにすると試行の数えが0に戻り、上限に当たらなくなる
func (d GateDecision) Outcome() (Outcome, bool) {
	switch d {
	case GatePass, GateAbandon:
		return Progressed, true
	case GateRedo, GateBack:
		return Reaped, true
	case GateAsk:
		return Asked, true
	}
	return "", false
}

type Reason string

const (
	ReplyRecorded    Reason = "reply_recorded"
	ReplyRefused     Reason = "reply_refused"
	NoReply          Reason = "no_reply"
	LeaseExpired     Reason = "lease_expired"
	RunnerGone       Reason = "runner_gone"
	UsageLimit       Reason = "usage_limit"
	ProviderDown     Reason = "provider_unreachable"
	PermissionDenied Reason = "permission_denied"
)

func Reasons() []Reason {
	return []Reason{ReplyRecorded, ReplyRefused, NoReply, LeaseExpired, RunnerGone, UsageLimit, ProviderDown, PermissionDenied}
}

type EscalationCause string

const (
	LimitReached    EscalationCause = "limit_reached"
	RescheduleLimit EscalationCause = "reschedule_limit"
	RunTimeLimit    EscalationCause = "run_time_limit"
	TokenLimit      EscalationCause = "token_limit"
	ReviewLimit     EscalationCause = "review_limit"
	RestartBurst    EscalationCause = "restart_burst"
	Occupied        EscalationCause = "occupied"
	UnreadableLines EscalationCause = "unreadable_lines"
	PreflightDenied EscalationCause = "preflight_denied"
	RepeatedDenial  EscalationCause = "repeated_denial"
)

func EscalationCauses() []EscalationCause {
	return []EscalationCause{LimitReached, RescheduleLimit, RunTimeLimit, TokenLimit, ReviewLimit, RestartBurst, Occupied, UnreadableLines,
		PreflightDenied, RepeatedDenial}
}

type Instruction string

const (
	Retry   Instruction = "retry"
	Abandon Instruction = "abandon"
	Halt    Instruction = "halt"
)

func Instructions() []Instruction {
	return []Instruction{Retry, Abandon, Halt}
}

type Instant int64

func (i Instant) IsZero() bool {
	return i == 0
}

type Span int64

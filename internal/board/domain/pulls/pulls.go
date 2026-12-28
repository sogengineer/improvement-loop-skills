//declscope:core

package pulls

type State string

const (
	StateOpen   State = "open"
	StateMerged State = "merged"
	StateClosed State = "closed"
)

type Conflict string

const (
	ConflictNone    Conflict = "none"
	ConflictFound   Conflict = "found"
	ConflictUnknown Conflict = "unknown"
)

type Checks string

const (
	ChecksPassed  Checks = "passed"
	ChecksFailed  Checks = "failed"
	ChecksRunning Checks = "running"
	ChecksNone    Checks = "none"
	ChecksUnknown Checks = "unknown"
)

// WHY: 空の字は Judge では「マージしてよい」、まとめてマージの途中では「まだ」になる
type Result string

const (
	Pass             Result = ""
	ResultMerged     Result = "merged"
	ResultRefused    Result = "refused"
	ResultClosed     Result = "closed"
	ResultMoved      Result = "moved"
	ResultQueue      Result = "queue"
	ResultDraft      Result = "draft"
	ResultBusy       Result = "busy"
	ResultConflict   Result = "conflict"
	ResultUnknown    Result = "unknown"
	ResultChecks     Result = "checks"
	ResultUnapproved Result = "unapproved"
	ResultFailed     Result = "failed"
	ResultUnsure     Result = "unsure"
	ResultUnsent     Result = "unsent"
	ResultPartial    Result = "partial"
	ResultElsewhere  Result = "elsewhere"
)

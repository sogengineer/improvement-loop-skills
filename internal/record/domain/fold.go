//declscope:core

package domain

import "fmt"

type LaneState string

const (
	Pending         LaneState = "pending"
	Running         LaneState = "running"
	UpForReschedule LaneState = "up_for_reschedule"
	Escalated       LaneState = "escalated"
	AwaitingAnswer  LaneState = "awaiting_answer"
	Closed          LaneState = "closed"
)

type RefusedError struct {
	kind EntryKind
	lane string
	why  string
}

func (e *RefusedError) Error() string {
	return fmt.Sprintf("記録の行（%s・レーン %q）を受け付けない: %s", e.kind, e.lane, e.why)
}

//declscope:shared
func refused(e Entry, why string) error {
	return &RefusedError{kind: e.Kind(), lane: e.Lane(), why: why}
}

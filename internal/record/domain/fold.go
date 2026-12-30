//declscope:core

package domain

import "github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"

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
}

func (e *RefusedError) Error() string {
	return string(e.kind)
}

//declscope:shared
func refused(e Entry, why message.Text) error {
	return message.Errorf("記録の行（%w・レーン %q）を受け付けない: %s", "The record line (%w, lane %q) was refused: %s",
		&RefusedError{kind: e.Kind()}, e.Lane(), why)
}

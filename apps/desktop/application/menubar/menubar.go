//declscope:core

package menubar

import (
	"strconv"

	"github.com/sogengineer/improvement-loop-skills/apps/desktop/application/wording"
	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardalert"
	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardview"
)

const (
	listed   = 10
	doneHash = "#view=done"
)

type Action int

const (
	ActionNone Action = iota
	ActionOpen
	ActionShow
	ActionQuit
	ActionSeparator
)

type Entry struct {
	Label  string
	Action Action
	Hash   string
}

type State struct {
	Badge   string
	Entries []Entry
}

// WHY: 1回目の読みの前に「対応待ちはありません」と出すと、読めていないのに無いと伝わる
func Unread() State { return State{Entries: footer()} }

func Of(b boardview.Board) State {
	count, turns := boardalert.Count(b), boardalert.Turns(b)
	out := State{Entries: []Entry{{Label: wording.NoTurns}}}
	if count > 0 {
		out.Badge = strconv.Itoa(count)
		out.Entries[0].Label = wording.Turns(count)
	}
	for _, n := range turns[:min(len(turns), listed)] {
		out.Entries = append(out.Entries, Entry{Label: wording.Subject(n), Action: ActionOpen, Hash: boardalert.Hash(n)})
	}
	if len(turns) > listed {
		out.Entries = append(out.Entries, Entry{Label: wording.More(len(turns) - listed), Action: ActionShow})
	}
	if ready := len(boardalert.Ready(b)); ready > 0 {
		out.Entries = append(out.Entries, Entry{Action: ActionSeparator}, Entry{Label: wording.Ready(ready), Action: ActionOpen, Hash: doneHash})
	}
	out.Entries = append(out.Entries, Entry{Action: ActionSeparator})
	out.Entries = append(out.Entries, footer()...)
	return out
}

func footer() []Entry {
	return []Entry{{Label: wording.OpenBoard, Action: ActionShow}, {Label: wording.QuitShort, Action: ActionQuit}}
}

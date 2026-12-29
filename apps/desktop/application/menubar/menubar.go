//declscope:core

package menubar

import (
	"strconv"

	"github.com/sogengineer/improvement-loop-skills/apps/desktop/application/wording"
	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardalert"
	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardview"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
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
func Unread(language message.Language) State { return State{Entries: footer(language)} }

func Of(b boardview.Board, language message.Language) State {
	count, turns := boardalert.Count(b), boardalert.Turns(b)
	out := State{Entries: []Entry{{Label: wording.NoTurns.In(language)}}}
	if count > 0 {
		out.Badge = strconv.Itoa(count)
		out.Entries[0].Label = wording.Turns(count).In(language)
	}
	for _, n := range turns[:min(len(turns), listed)] {
		out.Entries = append(out.Entries, Entry{Label: wording.Subject(n, language), Action: ActionOpen, Hash: boardalert.Hash(n)})
	}
	if len(turns) > listed {
		out.Entries = append(out.Entries, Entry{Label: wording.More(len(turns) - listed).In(language), Action: ActionShow})
	}
	if ready := len(boardalert.Ready(b)); ready > 0 {
		label := wording.Ready(ready).In(language)
		out.Entries = append(out.Entries, Entry{Action: ActionSeparator}, Entry{Label: label, Action: ActionOpen, Hash: doneHash})
	}
	out.Entries = append(out.Entries, Entry{Action: ActionSeparator})
	out.Entries = append(out.Entries, footer(language)...)
	return out
}

func footer(language message.Language) []Entry {
	return []Entry{{Label: wording.OpenBoard.In(language), Action: ActionShow}, {Label: wording.QuitShort.In(language), Action: ActionQuit}}
}

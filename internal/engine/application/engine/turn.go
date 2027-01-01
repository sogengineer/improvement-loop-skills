//declscope:core

package engine

import (
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/progress"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

// WHY: Text はエージェントが書いた字を含みうるので、通知のコマンドの語には差し込まない
type YourTurn struct {
	Lane     string `json:"lane"`
	Question bool   `json:"question"`
	Text     string `json:"text"`
}

// WHY: 居残りの印の付いた「実行の終わり」もエスカレーションになるので、外すと通知が出ない
func YourTurnOf(e domain.Entry) (YourTurn, bool) {
	asked := e.Kind() == domain.RunEnded && e.Outcome() == domain.Asked
	if !asked && e.Kind() != domain.EscalatedKind && (e.Kind() != domain.RunEnded || !e.Occupied()) {
		return YourTurn{}, false
	}
	return YourTurn{Lane: e.Lane(), Question: asked, Text: TurnText(e, message.Japanese)}, true
}

// WHY: YourTurnOf が対応待ちとしない行に使うと、居残りの文が出る
func TurnText(e domain.Entry, l message.Language) string {
	switch {
	case e.Kind() == domain.RunEnded && e.Outcome() == domain.Asked:
		return questionsText(e, l)
	case e.Kind() == domain.EscalatedKind:
		return escalationText(e.Cause(), e.Note(), l)
	}
	return oneLine(message.New("エスカレーション %s: worktree の居残りが消えない（終了理由 %s）",
		"Escalation %s: processes left in the worktree do not go away (termination reason %s)",
		string(domain.Occupied), string(e.Reason())).In(l) + " " + e.Note())
}

// WHY: 追うのをやめた文は字の一致で見分けるので、記録は日本語のまま、出すときだけ英語にする
func NoteIn(note string, l message.Language) string {
	if l != message.English || note != FollowEndNote {
		return note
	}
	return "Seven days after the last round closed, a PR from this loop was still open, so the runner stopped " +
		"following it to take in main and exited. A person must merge or close the open PR"
}

func questionsText(e domain.Entry, l message.Language) string {
	r, ok := result.Decode(e.StepResult())
	if !ok || len(r.Questions) == 0 {
		return message.New("問い（結果の字を読めない。記録の行を見る）", "Question (the result cannot be read; see the log entry)").In(l)
	}
	parts := make([]string, 0, len(r.Questions))
	for _, q := range r.Questions {
		ids := make([]string, 0, len(q.Choices))
		for _, c := range q.Choices {
			ids = append(ids, c.ID)
		}
		parts = append(parts, message.New("問い %s「%s」選択肢 %s", `question %s "%s" choices %s`,
			q.ID, q.Title, strings.Join(ids, message.New("・", ", ").In(l))).In(l))
	}
	return oneLine(strings.Join(parts, " / "))
}

func oneLine(text string) string { return strings.Join(strings.Fields(text), " ") }

// WHY: 画面と状態のコマンドが別々に決めると、対応待ちの件数と勧める操作が食い違う
func AwaitsResume(entries []domain.Entry, held bool) bool {
	rec, _ := domain.FoldRecord(entries)
	return (!held || rec.Stall() != "" && !rec.Halted()) && !Finished(entries)
}

func wholeLoopText(rec domain.Record, l message.Language) string {
	switch {
	case rec.Stall() != "":
		return escalationText(rec.Stall(), rec.StallNote(), l)
	case rec.Halted():
		return message.New("人が止めて、ランナーが終わった", "A person halted the loop and the runner exited").In(l)
	}
	return message.New("ランナーが動いていない（落ちたか、まだ起こしていない）",
		"The runner is not running (it crashed, or has not been started)").In(l)
}

func escalationText(cause domain.EscalationCause, note string, l message.Language) string {
	text := message.New("エスカレーション %s: %s", "Escalation %s: %s", string(cause), NoteIn(note, l)).In(l)
	return oneLine(strings.TrimSuffix(text, ": "))
}

func YourTurns(entries []domain.Entry, held bool) []YourTurn {
	return YourTurnsIn(entries, held, message.Japanese)
}

func YourTurnsIn(entries []domain.Entry, held bool, l message.Language) []YourTurn {
	rec, _ := domain.FoldRecord(entries)
	last, turns, out := map[string]int{}, []YourTurn{}, []YourTurn{}
	for _, e := range entries {
		if t, ok := YourTurnOf(e); ok {
			t.Text = TurnText(e, l)
			last[t.Lane], turns = len(turns), append(turns, t)
		}
	}
	for i, t := range turns {
		state := rec.Lane(t.Lane).State()
		if last[t.Lane] == i && t.Lane != "" && (state == domain.AwaitingAnswer || state == domain.Escalated) {
			out = append(out, t)
		}
	}
	if AwaitsResume(entries, held) {
		out = append(out, YourTurn{Text: wholeLoopText(rec, l)})
	}
	return out
}

// WHY: 問いの字を読めないときに断ると、そのレーンは答え待ちから出られない
func CheckAnswer(entries []domain.Entry, lane string, a result.Answer, l message.Language) error {
	for i := len(entries) - 1; i >= 0; i-- {
		if e := entries[i]; e.Kind() == domain.RunEnded && e.Lane() == lane && e.Outcome() == domain.Asked {
			r, ok := result.Decode(e.StepResult())
			if !ok || len(r.Questions) == 0 {
				return nil
			}
			for _, q := range r.Questions {
				for _, c := range q.Choices {
					if q.ID == a.Question && c.ID == a.Choice {
						return nil
					}
				}
			}
			return errors.New(message.New("問い %s の選択肢 %s は、レーン %s が問うた物に無い（%s）",
				"Choice %[2]s of question %[1]s is not among what lane %[3]s asked (%[4]s)",
				a.Question, a.Choice, lane, questionsText(e, l)).In(l))
		}
	}
	return nil
}

type SteerRefusal string

const (
	SteerUnknown    SteerRefusal = "unknown"
	SteerEmpty      SteerRefusal = "empty"
	SteerLong       SteerRefusal = "long"
	SteerFull       SteerRefusal = "full"
	SteerPublishing SteerRefusal = "publishing"
	SteerClosed     SteerRefusal = "closed"
	SteerOldRunner  SteerRefusal = "old_runner"

	steerRunes = 2000
	steerCount = 20
)

func CheckSteer(entries []domain.Entry, lane, text string) SteerRefusal {
	switch why := SteerBlocked(entries, lane); {
	case why != "":
		return why
	case strings.TrimSpace(text) == "":
		return SteerEmpty
	case utf8.RuneCountInString(text) > steerRunes:
		return SteerLong
	}
	return ""
}

func SteerBlocked(entries []domain.Entry, lane string) SteerRefusal {
	t, known := progress.FoldWith(entries, Readings).ThemeAt(lane)
	rec, _ := domain.FoldRecord(entries)
	l, old := rec.Lane(lane), false
	for _, e := range entries {
		if e.Kind() == domain.Booted {
			old = e.EngineVersion() == ""
		}
	}
	switch {
	case !known:
		return SteerUnknown
	case l.State() == domain.Closed || t.Undrafted():
		return SteerClosed
	case l.Open() && l.Run().Step() == domain.StepPublish:
		return SteerPublishing
	case t.Steers() >= steerCount:
		return SteerFull
	case old:
		return SteerOldRunner
	}
	return ""
}

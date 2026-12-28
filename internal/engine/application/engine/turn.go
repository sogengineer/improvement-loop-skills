//declscope:core

package engine

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/progress"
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
	switch {
	case e.Kind() == domain.RunEnded && e.Outcome() == domain.Asked:
		return YourTurn{Lane: e.Lane(), Question: true, Text: questionsText(e)}, true
	case e.Kind() == domain.EscalatedKind:
		return YourTurn{Lane: e.Lane(), Text: escalationText(e.Cause(), e.Note())}, true
	case e.Kind() == domain.RunEnded && e.Occupied():
		return YourTurn{Lane: e.Lane(), Text: oneLine("エスカレーション " + string(domain.Occupied) + ": worktree の居残りが消えない（終了理由 " + string(e.Reason()) + "）")}, true
	}
	return YourTurn{}, false
}

func questionsText(e domain.Entry) string {
	r, ok := result.Decode(e.StepResult())
	if !ok || len(r.Questions) == 0 {
		return "問い（結果の字を読めない。記録の行を見る）"
	}
	parts := make([]string, 0, len(r.Questions))
	for _, q := range r.Questions {
		ids := make([]string, 0, len(q.Choices))
		for _, c := range q.Choices {
			ids = append(ids, c.ID)
		}
		parts = append(parts, fmt.Sprintf("問い %s「%s」選択肢 %s", q.ID, q.Title, strings.Join(ids, "・")))
	}
	return oneLine(strings.Join(parts, " / "))
}

func oneLine(text string) string { return strings.Join(strings.Fields(text), " ") }

// WHY: 画面と状態のコマンドが別々に決めると、対応待ちの件数と勧める操作が食い違う
func AwaitsResume(entries []domain.Entry, held bool) bool {
	rec, _ := domain.FoldRecord(entries)
	return (!held || rec.Stall() != "" && !rec.Halted()) && !Finished(entries)
}

func wholeLoopText(rec domain.Record) string {
	switch {
	case rec.Stall() != "":
		return escalationText(rec.Stall(), rec.StallNote())
	case rec.Halted():
		return "人が止めて、ランナーが終わった"
	}
	return "ランナーが動いていない（落ちたか、まだ起こしていない）"
}

func escalationText(cause domain.EscalationCause, note string) string {
	return oneLine(strings.TrimSuffix("エスカレーション "+string(cause)+": "+note, ": "))
}

func YourTurns(entries []domain.Entry, held bool) []YourTurn {
	rec, _ := domain.FoldRecord(entries)
	last, turns, out := map[string]int{}, []YourTurn{}, []YourTurn{}
	for _, e := range entries {
		if t, ok := YourTurnOf(e); ok {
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
		out = append(out, YourTurn{Text: wholeLoopText(rec)})
	}
	return out
}

// WHY: 問いの字を読めないときに断ると、そのレーンは答え待ちから出られない
func CheckAnswer(entries []domain.Entry, lane string, a result.Answer) error {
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
			return fmt.Errorf("問い %s の選択肢 %s は、レーン %s が問うた物に無い（%s）", a.Question, a.Choice, lane, questionsText(e))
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

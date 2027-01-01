//declscope:core

package engine

import (
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func TestTheTurnTextTellsWhatIsLeftAndOldRowsReadTheSame(t *testing.T) {
	run := domain.NewRun(domain.StepDesign, domain.NewTarget("t", ""), 1)
	ended := domain.NewReapedEntry(domain.NewStamp(1, 1, "r1/t", 1), run, domain.LeaseExpired, true)
	escalated := domain.NewEscalatedEntry(domain.NewStamp(1, 1, "r1/t", 0), domain.Occupied, "", 0)
	old := map[message.Language]string{
		message.Japanese: "エスカレーション occupied: worktree の居残りが消えない（終了理由 lease_expired）",
		message.English:  "Escalation occupied: processes left in the worktree do not go away (termination reason lease_expired)",
	}
	for l, want := range old {
		if got := TurnText(ended, l); got != want {
			t.Errorf("残りの無い古い行の文が変わった（%s）: %q", l, got)
		}
		if got := TurnText(escalated, l); got != "Escalation occupied" && got != "エスカレーション occupied" {
			t.Errorf("残りの無い古い行の文が変わった（%s）: %q", l, got)
		}
		for _, e := range []domain.Entry{ended, escalated} {
			if got := TurnText(e.WithNote("7:node"), l); !strings.Contains(got, "7:node") {
				t.Errorf("残りが文に出ない（%s）: %q", l, got)
			}
		}
	}
}

func TestEveryRowThatHandsALaneToTheHumanIsYourTurn(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		rec := domain.NewRecord()
		var entries []domain.Entry
		lanes := []string{"r1", "r1/t"}
		for i := rapid.IntRange(1, 12).Draw(rt, "rows"); i > 0; i-- {
			lane := rapid.SampledFrom(lanes).Draw(rt, "lane")
			l := rec.Lane(lane)
			stamp := domain.NewStamp(domain.Instant(1000*(len(entries)+1)), 1, lane, l.Token())
			run := domain.NewRun(domain.StepDesign, domain.NewTarget("t", ""), 1)
			var e domain.Entry
			switch kind := rapid.IntRange(0, 4).Draw(rt, "kind"); {
			case !l.Open():
				e = domain.NewIssuedEntry(domain.NewStamp(stamp.At(), 1, lane, l.Token()+1), run, stamp.At().Add(domain.Hour))
				if kind == 4 {
					e = domain.NewInstructionEntry(domain.NewStamp(stamp.At(), 1, lane, 0), domain.Retry)
				}
			case kind == 0:
				e = domain.NewReapedEntry(stamp, run, domain.LeaseExpired, rapid.Bool().Draw(rt, "occupied"))
			case kind == 1:
				e, _ = domain.NewJudgedEntry(stamp, run, domain.GateAsk, false, "{}") // WHY: 知っている通過判定の値
			case kind == 2:
				e, _ = domain.NewJudgedEntry(stamp, run, domain.GateRedo, false, "{}") // WHY: 知っている通過判定の値
			default:
				e = domain.NewReapedEntry(stamp, run, domain.RunnerGone, true)
			}
			if e.Kind() == domain.RunEnded {
				e = e.WithUsage(domain.NewMissingUsage("試験"))
			}
			next, err := rec.Apply(e)
			if err != nil {
				continue
			}
			before, after := rec.Lane(lane).State(), next.Lane(lane).State()
			handed := before != after && (after == domain.Escalated || after == domain.AwaitingAnswer)
			if _, turn := YourTurnOf(e); handed && !turn {
				rt.Fatalf("レーン %s を %s へ移した %s の行が人の番にならない（居残り %v）", lane, after, e.Kind(), e.Occupied())
			}
			rec, entries = next, append(entries, e)
		}
		human := 0
		for _, lane := range lanes {
			if s := rec.Lane(lane).State(); s == domain.Escalated || s == domain.AwaitingAnswer {
				human++
			}
		}
		if got := len(YourTurns(entries, true)); got != human {
			rt.Fatalf("あなたの対応待ちが %d 件（人の対応待ちのレーンは %d）", got, human)
		}
	})
}

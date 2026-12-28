//declscope:core

package engine

import (
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func limited(o shape.Order) shape.Outcome {
	return shape.Outcome{Lane: o.Lane, Token: o.Token, Step: o.Step, Reason: domain.UsageLimit, Usage: domain.NewMissingUsage("not_reported")}
}

func engineWith(f *fakeFiles, fallback string) *Engine {
	opts := Options{Loop: "/loop", Project: "/proj", Worktrees: "/wt", Prefix: "p-", AdoptCap: 2,
		Models: map[domain.StepID]string{domain.StepImplement: "sonnet", domain.StepReview: "codex"}, Fallback: fallback}
	return NewEngine(opts, f, f, f, f.now)
}

func wake(f *fakeFiles, entries []domain.Entry, lane string) []domain.Entry {
	return append(entries, domain.NewWokeEntry(domain.NewStamp(f.now(), 1, lane, 0)))
}

func toReview(t *testing.T, e *Engine, f *fakeFiles) []domain.Entry {
	entries := []domain.Entry{domain.NewLoopStartedEntry(1, "go-2", "d", 1)}
	for i := 0; i < 10; i++ {
		tickets, err := e.Tickets(entries, 0)
		if err != nil || len(tickets) == 0 {
			t.Fatalf("独立レビューの券まで進まない: %v", err)
		}
		if tickets[0].Run.Step() == domain.StepReview {
			return entries
		}
		entries = runTicket(t, e, f, entries, tickets[0], happy)
	}
	t.Fatal("独立レビューの券が出ない")
	return nil
}

func TestAReviewAtTheLimitMovesToTheFallbackSeatAtOnceAndBackToTheIndependentSeatAfterAWait(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		fallback := rapid.SampledFrom([]string{"fable", "opus", ""}).Draw(rt, "fallback")
		plan := rapid.SliceOfN(rapid.Bool(), 0, 7).Draw(rt, "limits")
		f := newFakeFiles()
		e := engineWith(f, fallback)
		entries := toReview(t, e, f)
		prevSeat, prevLimit := "", false
		for i := 0; ; i++ {
			tickets := mustTickets(t, e, entries)
			if len(tickets) != 1 || tickets[0].Run.Step() != domain.StepReview {
				break
			}
			tk := tickets[0]
			wantSeat, wantModel := SeatIndependent, "codex"
			if prevLimit && prevSeat == SeatIndependent && fallback != "" {
				wantSeat, wantModel = SeatFallback, fallback
			}
			if tk.Seat != wantSeat || tk.Model != wantModel {
				rt.Fatalf("%d 回目の席 %s・%s（期待 %s・%s。前の席 %s・上限 %v・代わりの設定 %q）", i, tk.Seat, tk.Model, wantSeat, wantModel, prevSeat, prevLimit, fallback)
			}
			limit := i < len(plan) && plan[i]
			if limit {
				entries = runTicket(t, e, f, entries, tk, limited)
				last := entries[len(entries)-1]
				immediately := tk.Seat == SeatIndependent && fallback != ""
				if last.Outcome() != domain.Deferred || (last.WakeAt() == last.At()) != immediately || last.WakeAt() < last.At() {
					rt.Fatalf("上限の後の待ち: 席 %s・代わりの設定 %q・行の時刻 %d・明け %d", tk.Seat, fallback, last.At(), last.WakeAt())
				}
				entries = wake(f, entries, tk.Lane)
			} else {
				entries = runTicket(t, e, f, entries, tk, happy)
			}
			prevSeat, prevLimit = tk.Seat, limit
			if !limit {
				break
			}
		}
		rec, _ := domain.FoldRecord(entries)
		decided := 0
		for _, en := range entries {
			if en.Kind() == domain.RunEnded && en.Run().Step() == domain.StepReview && en.Reason() == domain.ReplyRecorded {
				decided++
			}
		}
		if decided > 1 || rec.Lane("r1/t").TriesAt(domain.StepReview) != 0 {
			rt.Fatalf("独立レビューの判定が %d 個・上限の終わりを試行に数えた %d", decided, rec.Lane("r1/t").TriesAt(domain.StepReview))
		}
	})
}

func TestOnlyTheReviewStepEverGetsTheFallbackSeatAndModel(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		plan := rapid.SliceOfN(rapid.Bool(), 0, 16).Draw(rt, "limits")
		f := newFakeFiles()
		e := engineWith(f, "fable")
		entries := []domain.Entry{domain.NewLoopStartedEntry(1, "go-2", "d", 1)}
		for i := 0; i < 40; i++ {
			tickets := mustTickets(t, e, entries)
			if len(tickets) == 0 {
				break
			}
			tk := tickets[0]
			if (tk.Seat == SeatFallback) != (tk.Model == "fable") || (tk.Seat != SeatMain) != (tk.Run.Step() == domain.StepReview) {
				rt.Fatalf("%s の券の席 %s・モデル %s", tk.Run.Step(), tk.Seat, tk.Model)
			}
			if i < len(plan) && plan[i] {
				entries = wake(f, runTicket(t, e, f, entries, tk, limited), tk.Lane)
				continue
			}
			entries = runTicket(t, e, f, entries, tk, happy)
		}
	})
}

func fallbackRows(seat string, model string, round int, lane string, token int64, spawned bool) []domain.Entry {
	run := domain.NewRun(domain.StepReview, domain.NewTarget("t", ""), 1)
	stamp := domain.NewStamp(domain.Instant(100+token), round, lane, token)
	rows := []domain.Entry{domain.NewIssuedEntry(stamp, run, 9999).WithSeat(model, seat)}
	if spawned {
		rows = append(rows, domain.NewSpawnedEntry(stamp, domain.NewGroup(9, "s")))
	}
	return rows
}

func TestThePullNameTheFallbackOnlyWhenThisThemeActuallyRanAReviewThereThisRound(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		var entries []domain.Entry
		want := ""
		n := rapid.IntRange(0, 6).Draw(rt, "n")
		for i := 0; i < n; i++ {
			seat := rapid.SampledFrom([]string{SeatIndependent, SeatFallback}).Draw(rt, "seat")
			round := rapid.IntRange(1, 2).Draw(rt, "round")
			lane := rapid.SampledFrom([]string{"r1/t", "r1/u", "r2/t"}).Draw(rt, "lane")
			spawned := rapid.Bool().Draw(rt, "spawned")
			model := rapid.SampledFrom([]string{"fable", "opus"}).Draw(rt, "model")
			entries = append(entries, fallbackRows(seat, model, round, lane, int64(i+1), spawned)...)
			if seat == SeatFallback && round == 1 && lane == "r1/t" && spawned {
				want = model
			}
		}
		note := fallbackNote(entries, 1, "r1/t")
		if (want != "") != (note != "") || (want != "" && (!strings.Contains(note, want) || !strings.Contains(note, sameModelNote))) {
			rt.Fatalf("断り書き %q（代わりの席で起きた独立レビューのモデル %q）", note, want)
		}
	})
}

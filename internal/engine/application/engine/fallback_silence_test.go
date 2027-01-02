//declscope:core

package engine

import (
	"fmt"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

const (
	silenceUnreadable = "返事の囲みが無い"
	silenceMisshapen  = "```loop-result\n{\"review\":1}\n```"
)

// WHY: リース切れとランナーの停止は返答が無く、ランナーが直接「回収」の行を足すので、包みの結果を通さない
func silenceEnd(t *testing.T, e *Engine, f *fakeFiles, entries []domain.Entry, tk Ticket, reason domain.Reason, reply string) []domain.Entry {
	t.Helper()
	switch reason {
	case domain.ReplyRecorded:
		return runTicket(t, e, f, entries, tk, happy)
	case domain.LeaseExpired, domain.RunnerGone:
		rec, _ := domain.FoldRecord(entries)
		token := rec.Lane(tk.Lane).Token() + 1
		stamp := domain.NewStamp(f.now(), tk.Round, tk.Lane, token)
		return append(entries, domain.NewIssuedEntry(stamp, tk.Run, stamp.At().Add(domain.Minute)).WithSeat(tk.Model, tk.Seat),
			domain.NewSpawnedEntry(stamp, domain.NewGroup(9, "s")), e.HandOver(domain.NewReapedEntry(stamp, tk.Run, reason, false), tk.Seat))
	}
	return runTicket(t, e, f, entries, tk, func(o shape.Order) shape.Outcome {
		out := shape.Outcome{Lane: o.Lane, Token: o.Token, Step: o.Step, Reason: reason, Usage: domain.NewMissingUsage("not_reported")}
		if reason == domain.ReplyRefused {
			out.Refusal, out.Reply = []string{"形が違う"}, reply
		}
		return out
	})
}

func silenceNext(t *testing.T, e *Engine, f *fakeFiles, entries []domain.Entry) ([]domain.Entry, Ticket) {
	t.Helper()
	rec, _ := domain.FoldRecord(entries)
	if rec.Lane("r1/t").State() == domain.UpForReschedule {
		entries = wake(f, entries, "r1/t")
	}
	tickets := mustTickets(t, e, entries)
	if len(tickets) != 1 || tickets[0].Run.Step() != domain.StepReview {
		t.Fatalf("次の独立レビューの券が出ない %+v", tickets)
	}
	return entries, tickets[0]
}

func silenceWant(seat string, reason domain.Reason) string {
	switch reason {
	case domain.ReplyRecorded:
		return SeatIndependent
	case domain.ReplyRefused, domain.RunnerGone:
		return seat
	case domain.UsageLimit:
		if seat == SeatIndependent {
			return SeatFallback
		}
		return SeatIndependent
	}
	return SeatFallback
}

func TestEveryEndOfAReviewOnEachSeatDecidesTheNextSeat(t *testing.T) {
	for _, fallback := range []string{"fable", ""} {
		for _, from := range []string{SeatIndependent, SeatFallback} {
			for _, reason := range domain.Reasons() {
				if from == SeatFallback && fallback == "" {
					continue
				}
				t.Run(fmt.Sprintf("%s/%s/%q", from, reason, fallback), func(t *testing.T) {
					f := newFakeFiles()
					e := engineWith(f, fallback)
					entries := toReview(t, e, f)
					entries, tk := silenceNext(t, e, f, entries)
					if from == SeatFallback {
						entries = silenceEnd(t, e, f, entries, tk, domain.NoReply, "")
						entries, tk = silenceNext(t, e, f, entries)
					}
					if tk.Seat != from {
						t.Fatalf("始める席 %s（期待 %s）", tk.Seat, from)
					}
					entries = silenceEnd(t, e, f, entries, tk, reason, silenceMisshapen)
					last := entries[len(entries)-1]
					if reason != domain.ReplyRecorded && last.Reason() != reason {
						t.Fatalf("終了理由 %s（期待 %s）", last.Reason(), reason)
					}
					immediate := from == SeatIndependent && fallback != ""
					if last.Outcome() == domain.Deferred && (last.WakeAt() == last.At()) != immediate {
						t.Fatalf("待ち: 席 %s・行の時刻 %d・明け %d", from, last.At(), last.WakeAt())
					}
					if reason == domain.ReplyRecorded {
						return
					}
					want, model := SeatIndependent, "codex"
					if fallback != "" && silenceWant(from, reason) == SeatFallback {
						want, model = SeatFallback, fallback
					}
					_, next := silenceNext(t, e, f, entries)
					if next.Seat != want || next.Model != model {
						t.Fatalf("次の席 %s・%s（期待 %s・%s）", next.Seat, next.Model, want, model)
					}
				})
			}
		}
	}
}

func TestAnUnreadableReplyIsANoReplyOnlyOnTheIndependentSeatWithAFallback(t *testing.T) {
	for _, c := range []struct {
		fallback, from, reply string
		want                  domain.Reason
		next                  string
	}{
		{"fable", SeatIndependent, silenceUnreadable, domain.NoReply, SeatFallback},
		{"fable", SeatIndependent, silenceMisshapen, domain.ReplyRefused, SeatIndependent},
		{"fable", SeatIndependent, "", domain.ReplyRefused, SeatIndependent},
		{"fable", SeatFallback, silenceUnreadable, domain.ReplyRefused, SeatFallback},
		{"fable", SeatFallback, silenceMisshapen, domain.ReplyRefused, SeatFallback},
		{"", SeatIndependent, silenceUnreadable, domain.ReplyRefused, SeatIndependent},
	} {
		f := newFakeFiles()
		e := engineWith(f, c.fallback)
		entries := toReview(t, e, f)
		entries, tk := silenceNext(t, e, f, entries)
		if c.from == SeatFallback {
			entries = silenceEnd(t, e, f, entries, tk, domain.NoReply, "")
			entries, tk = silenceNext(t, e, f, entries)
		}
		entries = silenceEnd(t, e, f, entries, tk, domain.ReplyRefused, c.reply)
		last := entries[len(entries)-1]
		_, next := silenceNext(t, e, f, entries)
		if last.Reason() != c.want || last.Note() != "形が違う" || next.Seat != c.next {
			t.Errorf("%+v: 終了理由 %s・note %q・次の席 %s", c, last.Reason(), last.Note(), next.Seat)
		}
	}
}

// WHY: 指摘で戻すと試行の数が残るので、次の回の返答なしも数えると代わりの席が起きる前に上限に着く
func TestASilentReviewAfterFindingsStillHandsOverToTheFallbackSeat(t *testing.T) {
	for _, reason := range silenceOnly() {
		t.Run(string(reason), func(t *testing.T) {
			f := newFakeFiles()
			e := engineWith(f, "fable")
			entries := toReview(t, e, f)
			for round := 1; round <= 3; round++ {
				entries = silenceToReview(t, e, f, entries)
				var tk Ticket
				entries, tk = silenceNext(t, e, f, entries)
				if tk.Seat != SeatIndependent || tk.Model != "codex" {
					t.Fatalf("%d 回目の最初の席 %s・%s", round, tk.Seat, tk.Model)
				}
				entries = silenceEnd(t, e, f, entries, tk, reason, "")
				var escalated bool
				if entries, escalated = silenceEscalate(f, entries); escalated {
					t.Fatalf("%d 回目: 代わりの席が起きる前に人に上がる %s", round, entries[len(entries)-1].Cause())
				}
				entries, tk = silenceNext(t, e, f, entries)
				if tk.Seat != SeatFallback {
					t.Fatalf("%d 回目で代わりの席へ移らない %s", round, tk.Seat)
				}
				entries = runTicket(t, e, f, entries, tk, silenceWithFinding)
			}
		})
	}
}

// WHY: 指摘で戻した後は実装と検査を通してから、次の独立レビューの券が出る
func silenceToReview(t *testing.T, e *Engine, f *fakeFiles, entries []domain.Entry) []domain.Entry {
	t.Helper()
	for i := 0; i < 10; i++ {
		tickets := mustTickets(t, e, entries)
		if len(tickets) != 1 || tickets[0].Run.Step() == domain.StepReview {
			return entries
		}
		entries = runTicket(t, e, f, entries, tickets[0], happy)
	}
	t.Fatal("次の独立レビューが起きない")
	return nil
}

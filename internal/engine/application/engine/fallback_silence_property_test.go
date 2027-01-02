//declscope:core

package engine

import (
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func TestLedgerPSof20(t *testing.T) {
	t.Log("P-SOF-20")
	TestAnyRunOfEndingsReachesTheGateOrAHumanAndOnlyMovesSeatsByTheTable(t)
}

func TestLedgerPSof21(t *testing.T) {
	t.Log("P-SOF-21")
	TestThePullBodyGivesExactlyTheReasonsThatMovedTheReviewToTheFallbackSeat(t)
}

func silenceEndings() []domain.Reason {
	return []domain.Reason{domain.NoReply, domain.LeaseExpired, domain.ProviderDown, domain.PermissionDenied,
		domain.ReplyRefused, domain.RunnerGone, domain.UsageLimit, domain.ReplyRecorded}
}

func silenceOnly() []domain.Reason {
	return []domain.Reason{domain.NoReply, domain.LeaseExpired, domain.ProviderDown, domain.PermissionDenied}
}

// WHY: ランナーと同じ上限で人に上げないと、並びが有限回で止まることを確かめられない
func silenceEscalate(f *fakeFiles, entries []domain.Entry) ([]domain.Entry, bool) {
	rec, _ := domain.FoldRecord(entries)
	l, limits := rec.Lane("r1/t"), domain.DefaultLimits()
	stamp := domain.NewStamp(f.now(), 1, "r1/t", 0)
	if l.State() == domain.UpForReschedule && limits.RescheduleExceeded(l) {
		return append(entries, domain.NewEscalatedEntry(stamp, domain.LimitReached, l.LastEnd(), 0)), true
	}
	if esc, hit := limits.LimitEscalation(stamp, rec, "r1/t", domain.StepReview); hit {
		return append(entries, esc), true
	}
	return entries, false
}

type silenceStep struct {
	seat   string
	reason domain.Reason
}

// WHY: 通過判定か人に着くまで回し、起こした席と終わり方の並びを返す
func silenceRun(rt *rapid.T, t *testing.T, e *Engine, f *fakeFiles, entries []domain.Entry, plan []domain.Reason) ([]domain.Entry, []silenceStep, bool) {
	var ran []silenceStep
	prevSeat, prevReason := "", domain.Reason("")
	for _, reason := range plan {
		var tk Ticket
		entries, tk = silenceNext(t, e, f, entries)
		want := SeatIndependent
		if prevSeat != "" {
			want = silenceWant(prevSeat, prevReason)
		}
		if tk.Seat != want {
			rt.Fatalf("席 %s（期待 %s。前の席 %s・終わり %s。並び %v）", tk.Seat, want, prevSeat, prevReason, ran)
		}
		entries = silenceEnd(t, e, f, entries, tk, reason, silenceMisshapen)
		ran = append(ran, silenceStep{tk.Seat, reason})
		prevSeat, prevReason = tk.Seat, reason
		if reason == domain.ReplyRecorded {
			return entries, ran, false
		}
		var escalated bool
		if entries, escalated = silenceEscalate(f, entries); escalated {
			return entries, ran, true
		}
	}
	rt.Fatalf("通過判定にも人にも着かない: %v", ran)
	return nil, nil, false
}

func silenceWithFinding(o shape.Order) shape.Outcome {
	out := happy(o)
	out.Result.Review = &result.Review{Findings: []result.Finding{{ID: "f1", Severity: "medium", Location: "a.go:1", Evidence: "e", Text: "x"}}}
	return out
}

func TestAnyRunOfEndingsReachesTheGateOrAHumanAndOnlyMovesSeatsByTheTable(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		kinds := silenceEndings()
		if rapid.Bool().Draw(rt, "silentOnly") {
			kinds = silenceOnly()
		}
		plan := rapid.SliceOfN(rapid.SampledFrom(kinds), 20, 20).Draw(rt, "plan")
		f := newFakeFiles()
		e := engineWith(f, "fable")
		entries := toReview(t, e, f)
		entries, ran, escalated := silenceRun(rt, t, e, f, entries, plan)
		if len(kinds) == len(silenceOnly()) {
			moves := 0
			for i := 1; i < len(ran); i++ {
				if ran[i].seat != ran[i-1].seat {
					moves++
				}
			}
			if moves > 1 {
				rt.Fatalf("返答なしだけで席が %d 回替わった: %v", moves, ran)
			}
		}
		if escalated {
			entries = append(entries, domain.NewInstructionEntry(domain.NewStamp(f.now(), 1, "r1/t", 0), domain.Retry))
			if _, tk := silenceNext(t, e, f, entries); tk.Seat != SeatIndependent {
				rt.Fatalf("「もう一度」の後の席 %s（並び %v）", tk.Seat, ran)
			}
			return
		}
		// WHY: 指摘で実装へ戻した次の回は、代わりの席が返答した後でも元の席から始まる
		rec, _ := domain.FoldRecord(entries)
		if rec.Lane("r1/t").TriesAt(domain.StepReview) != 0 || rec.Lane("r1/t").Rescheduled() != 0 {
			rt.Fatalf("通過判定の後に数が残った（並び %v）", ran)
		}
	})
}

func TestTheNextRoundAfterAFallbackReplyStartsOnTheIndependentSeat(t *testing.T) {
	f := newFakeFiles()
	e := engineWith(f, "fable")
	entries := toReview(t, e, f)
	entries, tk := silenceNext(t, e, f, entries)
	entries = silenceEnd(t, e, f, entries, tk, domain.NoReply, "")
	entries, tk = silenceNext(t, e, f, entries)
	if tk.Seat != SeatFallback {
		t.Fatalf("代わりの席へ移らない %s", tk.Seat)
	}
	entries = runTicket(t, e, f, entries, tk, silenceWithFinding)
	for i := 0; i < 10; i++ {
		tickets := mustTickets(t, e, entries)
		if len(tickets) == 0 {
			break
		}
		if tickets[0].Run.Step() == domain.StepReview {
			if tickets[0].Seat != SeatIndependent || tickets[0].Model != "codex" {
				t.Fatalf("次の回の席 %s・%s", tickets[0].Seat, tickets[0].Model)
			}
			return
		}
		entries = runTicket(t, e, f, entries, tickets[0], happy)
	}
	t.Fatal("次の回の独立レビューが起きない")
}

func TestThePullBodyGivesExactlyTheReasonsThatMovedTheReviewToTheFallbackSeat(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		language := rapid.SampledFrom([]message.Language{message.Japanese, message.English}).Draw(rt, "language")
		plan := rapid.SliceOfN(rapid.SampledFrom(silenceEndings()), 20, 20).Draw(rt, "plan")
		f := newFakeFiles()
		e := engineWith(f, "fable")
		entries, ran, _ := silenceRun(rt, t, e, f, toReview(t, e, f), plan)
		moved := map[string]bool{}
		var last domain.Reason
		for _, s := range ran {
			if s.seat == SeatIndependent {
				last = s.reason
			} else {
				moved[movedWhy(last).In(language)] = true
			}
		}
		body := fallbackText(language, entries, 1, "r1/t")
		if (body != "") != (len(moved) > 0) {
			rt.Fatalf("断り書き %q（並び %v）", body, ran)
		}
		for _, r := range silenceEndings() {
			why := movedWhy(r).In(language)
			if body != "" && strings.Contains(body, why) != moved[why] {
				rt.Fatalf("訳 %q の有無が違う: %q（並び %v）", why, body, ran)
			}
		}
	})
}

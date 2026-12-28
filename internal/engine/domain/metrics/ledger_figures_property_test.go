//declscope:namespace figure

package metrics_test

import (
	"math/rand"
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/metrics"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/progress"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func figureRun(step domain.StepID, theme string) domain.Run {
	return domain.NewRun(step, domain.NewTarget(theme, ""), 1)
}

func figureEnd(lane string, step domain.StepID, theme string, at domain.Instant, d domain.GateDecision, usage domain.Usage) domain.Entry {
	e, err := domain.NewJudgedEntry(domain.NewStamp(at, 1, lane, int64(at)), figureRun(step, theme), d, false, "{}")
	if err != nil {
		panic(err)
	}
	return e.WithSeat("m", "").WithUsage(usage)
}

func figureAdopt(themes ...string) progress.Progress {
	adopted := make([]progress.Adopted, 0, len(themes))
	for _, name := range themes {
		adopted = append(adopted, progress.NewAdopted(name, "ai"))
	}
	intake := figureEnd("r1", domain.StepIntake, "", 1, domain.GatePass, domain.NewUsage(1, 1, 1))
	return progress.FoldWith([]domain.Entry{intake}, func(domain.Entry) progress.Reading { return progress.NewIntakeReading(adopted) })
}

func TestTheGapsAreExactlyTheRunEndsWithoutTokensWithOrWithoutAReasonAndTheTokensCountOnlyRealRows(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		n := rapid.IntRange(0, 12).Draw(rt, "n")
		var entries []domain.Entry
		var gaps int
		var tokens int64
		for i := 0; i < n; i++ {
			at := domain.Instant(10 * (i + 2))
			var usage domain.Usage
			switch rapid.IntRange(0, 2).Draw(rt, "usage") {
			case 0:
				in, out := int64(rapid.IntRange(1, 99).Draw(rt, "in")), int64(rapid.IntRange(1, 99).Draw(rt, "out"))
				usage, tokens = domain.NewUsage(in, out, 0), tokens+in+out
			case 1:
				usage, gaps = domain.NewMissingUsage("not_reported"), gaps+1
			default:
				gaps++
			}
			entries = append(entries, figureEnd("r1/a", domain.StepDesign, "a", at, domain.GatePass, usage))
		}
		f := metrics.Count(entries, figureAdopt("a"), 1)
		if f.Gaps() != gaps || f.Tokens("m") != tokens {
			rt.Fatalf("記録の欠け %d（期待 %d）・トークン %d（期待 %d）", f.Gaps(), gaps, f.Tokens("m"), tokens)
		}
	})
}

type figureView struct {
	counts [10]int
	spans  [8]domain.Span
	tokens int64
}

func figureOf(f metrics.Figures) figureView {
	return figureView{
		counts: [10]int{f.Adopted(), f.Untouched(), f.AnsweredToPR(), f.Asks(), f.Restarts(), f.Reschedules(), f.PRs(), f.Gaps(), f.Answers(), f.Instructions()},
		spans: [8]domain.Span{f.MedianToPR(), f.RunTime(), f.AnswerWait(), f.RescheduleWait(), f.EscalationWait(), f.CheckTime(), f.HeavyCheckTime(),
			domain.Span(f.TakeIns())},
		tokens: f.Tokens("m"),
	}
}

func figureRow(rt *rapid.T, i int) domain.Entry {
	at := domain.Instant(10 * (i + 2))
	stamp := domain.NewStamp(at, 1, "r1/a", int64(at))
	run := figureRun(domain.StepPublish, "a")
	switch rapid.IntRange(0, 9).Draw(rt, "kind") {
	case 0:
		return domain.NewIssuedEntry(stamp, run, at+5)
	case 1:
		return domain.NewDeferredEntry(stamp, run, domain.UsageLimit, at+3)
	case 2:
		return figureEnd("r1/a", domain.StepDesign, "a", at, domain.GateAsk, domain.NewUsage(1, 2, 3))
	case 3:
		return domain.NewAnsweredEntry(stamp, `{"choice":"c"}`)
	case 4:
		return domain.NewWokeEntry(stamp)
	case 5:
		return domain.NewEscalatedEntry(stamp, domain.RescheduleLimit, domain.UsageLimit, 0)
	case 6:
		return domain.NewInstructionEntry(stamp, domain.Retry)
	case 7:
		return domain.NewCheckRanEntry(stamp, "go", "w", true, 7, "設定が変わった")
	case 8:
		return figureEnd("r1/a", domain.StepPublish, "a", at, domain.GatePass, domain.NewUsage(4, 5, 6))
	}
	return domain.NewReapedEntry(stamp, run, domain.NoReply, false)
}

func TestTheFiguresDoNotDependOnTheOrderTheRowsAreGiven(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		n := rapid.IntRange(0, 14).Draw(rt, "n")
		entries := make([]domain.Entry, 0, n)
		for i := 0; i < n; i++ {
			entries = append(entries, figureRow(rt, i))
		}
		shuffled := append([]domain.Entry(nil), entries...)
		rand.New(rand.NewSource(int64(rapid.IntRange(0, 1<<20).Draw(rt, "seed")))).Shuffle(n, func(i, j int) { shuffled[i], shuffled[j] = shuffled[j], shuffled[i] })
		p := figureAdopt("a")
		if figureOf(metrics.Count(entries, p, 1)) != figureOf(metrics.Count(shuffled, p, 1)) {
			rt.Fatalf("行の並びで数字が変わった")
		}
	})
}

func TestAThemeIsUntouchedExactlyWhenNoHumanActionCameBeforeItsPullRequest(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		names := []string{"a", "b", "c"}
		var entries []domain.Entry
		want, wantAnswered := 0, 0
		at := domain.Instant(100)
		next := func() domain.Instant { at += 10; return at }
		for _, name := range names {
			lane := "r1/" + name
			touches := rapid.SliceOfN(rapid.SampledFrom([]string{"ask", "answer", "escalate", "instruct"}), 0, 3).Draw(rt, name+"before")
			after := rapid.SliceOfN(rapid.SampledFrom([]string{"ask", "answer", "escalate", "instruct"}), 0, 3).Draw(rt, name+"after")
			hasPR := rapid.Bool().Draw(rt, name+"pr")
			put := func(kind string) {
				stamp := domain.NewStamp(next(), 1, lane, int64(at))
				switch kind {
				case "ask":
					entries = append(entries, figureEnd(lane, domain.StepDesign, name, at, domain.GateAsk, domain.NewUsage(1, 1, 1)))
				case "answer":
					entries = append(entries, domain.NewAnsweredEntry(stamp, `{"choice":"c"}`))
				case "escalate":
					entries = append(entries, domain.NewEscalatedEntry(stamp, domain.RescheduleLimit, domain.UsageLimit, 0))
				default:
					entries = append(entries, domain.NewInstructionEntry(stamp, domain.Retry))
				}
			}
			for _, k := range touches {
				put(k)
			}
			if hasPR {
				entries = append(entries, figureEnd(lane, domain.StepPublish, name, next(), domain.GatePass, domain.NewUsage(1, 1, 1)))
				for _, k := range after {
					put(k)
				}
			}
			escalated := false
			for _, k := range touches {
				escalated = escalated || k == "escalate" || k == "instruct"
			}
			switch {
			case !hasPR || escalated:
			case len(touches) == 0:
				want++
			default:
				wantAnswered++
			}
		}
		f := metrics.Count(entries, figureAdopt(names...), 1)
		if f.Untouched() != want || f.AnsweredToPR() != wantAnswered {
			rt.Fatalf("触らずに PR %d（期待 %d）・答えて PR %d（期待 %d）", f.Untouched(), want, f.AnsweredToPR(), wantAnswered)
		}
	})
}

func TestAnAnsweredRowWithNoTextIsNotAHumanAnswer(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		text := rapid.SampledFrom([]string{"", `{"choice":"c"}`}).Draw(rt, "text")
		entries := []domain.Entry{
			figureEnd("r1/a", domain.StepDesign, "a", 100, domain.GateAsk, domain.NewUsage(1, 1, 1)),
			domain.NewAnsweredEntry(domain.NewStamp(160, 1, "r1/a", 0), text),
			figureEnd("r1/a", domain.StepPublish, "a", 200, domain.GatePass, domain.NewUsage(1, 1, 1)),
		}
		f := metrics.Count(entries, figureAdopt("a"), 1)
		human := text != ""
		if (f.Answers() == 1) != human || (f.AnswerWait() == 60) != human || (f.AnswerWait() == 0) == human {
			rt.Fatalf("答えの字 %q: 答え %d・答え待ちの時間 %d", text, f.Answers(), f.AnswerWait())
		}
	})
}

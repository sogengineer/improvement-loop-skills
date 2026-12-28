//declscope:namespace hunt

package domain_test

import (
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

type huntRec struct {
	rec    domain.Record
	tokens map[string]int64
	at     domain.Instant
}

var huntAt = domain.Instant(1797552000000)

func newHuntRec() *huntRec {
	return &huntRec{rec: domain.NewRecord(), tokens: map[string]int64{}, at: huntAt}
}

func (h *huntRec) apply(e domain.Entry) bool {
	next, err := h.rec.Apply(e)
	if err == nil {
		h.rec = next
	}
	return err == nil
}

func (h *huntRec) stamp(lane string, token int64) domain.Stamp {
	h.at += 1000
	return domain.NewStamp(h.at, 1, lane, token)
}

func (h *huntRec) run(lane string, id domain.StepID, d domain.GateDecision, closes bool, tokens int64) bool {
	tok := h.rec.Lane(lane).Token() + 1
	run := domain.NewRun(id, domain.NewTarget("t", ""), 1)
	if !h.apply(domain.NewIssuedEntry(h.stamp(lane, tok), run, h.at.Add(domain.Hour))) {
		return false
	}
	end, err := domain.NewJudgedEntry(h.stamp(lane, tok), run, d, closes, "{}")
	if err != nil {
		panic(err)
	}
	return h.apply(end.WithSeat("m", "").WithUsage(domain.NewUsage(tokens, 0, 0)))
}

var huntSteps = []domain.StepID{domain.StepCheck, domain.StepReview, domain.StepAccept, domain.StepPublish, domain.StepImplement}

func TestClosingAThemeClosesItsLanes(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		h := newHuntRec()
		lanes := []string{"r1/t", "r1/t/a", "r1/t/b"}
		abandoned := false
		for i := rapid.IntRange(1, 20).Draw(r, "lines"); i > 0; i-- {
			lane := rapid.SampledFrom(lanes).Draw(r, "lane")
			switch rapid.IntRange(0, 4).Draw(r, "kind") {
			case 0:
				abandoned = h.apply(domain.NewInstructionEntry(h.stamp(lane, 0), domain.Abandon)) || abandoned
			case 1:
				h.apply(domain.NewEscalatedEntry(h.stamp(lane, 0), domain.LimitReached, domain.NoReply, 0))
			case 2:
				tok := h.rec.Lane(lane).Token() + 1
				h.apply(domain.NewIssuedEntry(h.stamp(lane, tok), domain.NewRun(domain.StepImplement, domain.NewTarget("t", ""), 1), h.at.Add(domain.Hour)))
			default:
				d := rapid.SampledFrom([]domain.GateDecision{domain.GatePass, domain.GateRedo, domain.GateAsk, domain.GateAbandon}).Draw(r, "decision")
				h.run(lane, domain.StepImplement, d, rapid.Bool().Draw(r, "closes"), 1)
			}
			if !abandoned && h.rec.Lane("r1/t").State() != domain.Closed {
				continue
			}
			for _, name := range lanes {
				if l := h.rec.Lane(name); !l.Open() && l.State() != domain.Closed {
					r.Fatalf("テーマが閉じたのに %s が %s のまま", name, l.State())
				}
			}
		}
		if h.rec.ThemeClosed("r1/t") && h.run("r1/t/main-1", domain.StepPublish, domain.GatePass, true, 1) && h.rec.Lane("r1/t/main-1").State() != domain.Closed {
			r.Fatal("main の取り込みのレーンが、通った PR の公開で閉じない")
		}
	})
}

func TestThemeTotalsSpanItsLanes(t *testing.T) {
	limits := domain.DefaultLimits()
	h := newHuntRec()
	lanes := []string{"r1/t", "r1/t/a", "r1/t/b"}
	for i := 0; i < 99; i++ {
		d := domain.GatePass
		if i%3 == 0 {
			d = domain.GateAsk
		}
		lane := lanes[i%3]
		h.run(lane, domain.StepImplement, d, false, 1)
		h.apply(domain.NewAnsweredEntry(h.stamp(lane, 0), "{}"))
	}
	if u := h.rec.ThemeUse("r1/t/a"); u.Tries() != 99 || u.Tokens() != 99 {
		t.Fatalf("テーマ全体の試行・トークンが合計でない: %d %d", u.Tries(), u.Tokens())
	}
	if _, hit := limits.ReachedIn(h.rec, "r1/t/b", domain.StepImplement); hit {
		t.Fatal("99 回で上限に当たった")
	}
	h.run("r1/t/b", domain.StepImplement, domain.GatePass, false, 1)
	if cause, hit := limits.ReachedIn(h.rec, "r1/t", domain.StepDesign); !hit || cause != domain.LimitReached {
		t.Fatalf("テーマ全体の試行100 回で上限に当たらない: %v %q", hit, cause)
	}
	big := newHuntRec()
	big.run("r1/t/a", domain.StepImplement, domain.GatePass, false, 100_000_000)
	big.run("r1/t", domain.StepCheck, domain.GatePass, false, 50_000_000)
	if cause, hit := limits.ReachedIn(big.rec, "r1/t/a", domain.StepImplement); !hit || cause != domain.TokenLimit {
		t.Fatalf("テーマ全体のトークン 150M で当たらない: %v %q", hit, cause)
	}
	big.apply(domain.NewEscalatedEntry(big.stamp("r1/t/a", 0), domain.TokenLimit, domain.ReplyRecorded, 0))
	big.apply(domain.NewInstructionEntry(big.stamp("r1/t/a", 0), domain.Retry))
	if u := big.rec.ThemeUse("r1/t"); u.Tries() != 0 || u.Tokens() != 0 || u.RanFor() != 0 {
		t.Fatalf("もう一度でテーマ全体の数えが0に戻らない: %+v", u)
	}
	slow := newHuntRec()
	for i := int64(1); i <= 2; i++ {
		run := domain.NewRun(domain.StepImplement, domain.NewTarget("t", "a"), 1)
		slow.apply(domain.NewIssuedEntry(domain.NewStamp(huntAt.Add(domain.Span(i)*6*domain.Hour), 1, "r1/t/a", i), run, huntAt.Add(domain.Span(i+1)*6*domain.Hour)))
		end, _ := domain.NewJudgedEntry(domain.NewStamp(huntAt.Add(domain.Span(i)*6*domain.Hour+5*domain.Hour), 1, "r1/t/a", i), run, domain.GateRedo, false, "{}") // WHY: やり直す は知っている値
		slow.apply(end.WithSeat("m", "").WithUsage(domain.NewUsage(1, 0, 0)))
	}
	if cause, hit := limits.WithStep(domain.StepImplement, 5, domain.Hour).ReachedIn(slow.rec, "r1/t", domain.StepCheck); !hit || cause != domain.RunTimeLimit {
		t.Fatalf("テーマ全体の実行中の時間10時間で当たらない: %v %q", hit, cause)
	}
}

func TestMainLaneFixGetsOneTry(t *testing.T) {
	limits := domain.DefaultLimits().WithStep(domain.StepImplement, 5, domain.Hour)
	h := newHuntRec()
	h.run("r1/t/main-1", domain.StepImplement, domain.GateRedo, false, 1)
	h.run("r1/t/a", domain.StepImplement, domain.GateRedo, false, 1)
	if _, hit := limits.ReachedIn(h.rec, "r1/t/main-1", domain.StepImplement); !hit {
		t.Fatal("main の取り込みの直しが1回通らなくても上限に当たらない")
	}
	if _, hit := limits.ReachedIn(h.rec, "r1/t/a", domain.StepImplement); hit {
		t.Fatal("スライスの実装が1回で上限に当たった")
	}
	if domain.ThemeOf("r1/t/main-1") != "r1/t" || !domain.ThemeMainLane("r1/t/main-1") || domain.ThemeMainLane("r1/t/a") || domain.ThemeOf("a") != "" {
		t.Fatal("レーンの名の読み方が違う")
	}
}

func TestThemeLimitEscalationIsToldApartByItsNote(t *testing.T) {
	limits := domain.DefaultLimits().WithThemeTries(4)
	h := newHuntRec()
	for _, lane := range []string{"r1/t/a", "r1/t/b", "r1/t/c", "r1/t/d"} {
		h.run(lane, domain.StepImplement, domain.GatePass, false, 1)
	}
	theme, hit := limits.LimitEscalation(h.stamp("r1/t", 0), h.rec, "r1/t", domain.StepCheck)
	if !hit || theme.Cause() != domain.LimitReached || theme.Note() != domain.ThemeLimitNote {
		t.Fatalf("テーマ全体の上限の行が note で分からない: %v %q %q", hit, theme.Cause(), theme.Note())
	}
	own := newHuntRec()
	for i := 0; i < 3; i++ {
		own.run("r1/t", domain.StepCheck, domain.GateRedo, false, 1)
	}
	lane, hit := domain.DefaultLimits().LimitEscalation(own.stamp("r1/t", 0), own.rec, "r1/t", domain.StepCheck)
	if !hit || lane.Cause() != domain.LimitReached || lane.Note() != "" {
		t.Fatalf("ステップの上限の行に note が付いた・当たらない: %v %q", hit, lane.Note())
	}
}

func TestStepLimitEscalationSaysWhyTheLastRunFailed(t *testing.T) {
	h := newHuntRec()
	for _, note := range []string{"古い理由", "", "bun: not found"} {
		tok := h.rec.Lane("r1/t").Token() + 1
		run := domain.NewRun(domain.StepPublish, domain.NewTarget("t", ""), 1)
		h.apply(domain.NewIssuedEntry(h.stamp("r1/t", tok), run, h.at.Add(domain.Hour)))
		end := domain.NewReapedEntry(h.stamp("r1/t", tok), run, domain.NoReply, false).WithSeat("m", "").WithUsage(domain.NewMissingUsage("試験")).WithNote(note)
		if !h.apply(end) {
			t.Fatal("終わりの行を受け付けない")
		}
		got, hit := domain.DefaultLimits().WithStep(domain.StepPublish, 1, domain.Hour).LimitEscalation(h.stamp("r1/t", 0), h.rec, "r1/t", domain.StepPublish)
		if !hit || got.Note() != note {
			t.Fatalf("最後の終わりの note %q が出ない: %v %q", note, hit, got.Note())
		}
	}
}

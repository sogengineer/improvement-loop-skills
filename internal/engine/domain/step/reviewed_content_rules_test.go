//declscope:namespace hunt

package step_test

import (
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/progress"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/step"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func (h *huntLoop) fix(commits int) {
	h.t.Helper()
	facts := step.NewImplementFacts(commits, nil, true, 0, false)
	if v := h.run("r1/t", domain.StepImplement, facts, progress.NewImplementReading(commits), ""); v.Decision() != domain.GatePass {
		h.t.Fatalf("直しの実装が通らない: %s", v.Why())
	}
}

func (h *huntLoop) themeStep() domain.StepID {
	for _, s := range step.Next(h.fold(), h.lanes) {
		if s.Lane() == "r1/t" {
			return s.Run().Step()
		}
	}
	return ""
}

func (h *huntLoop) reviewed() {
	h.start(huntSlice("a"))
	h.slice("a", domain.GatePass)
	h.pass(domain.StepCheck, step.NewCheckFacts(true, "w1"), "w1")
	h.pass(domain.StepReview, step.NewReviewFacts(0, 0), "")
}

func TestFixAfterAcceptGoesBackThroughReview(t *testing.T) {
	for commits, want := range map[int]domain.StepID{0: domain.StepAccept, 1: domain.StepReview} {
		h := newHuntLoop(t)
		h.reviewed()
		h.run("r1/t", domain.StepAccept, step.NewAcceptFacts(nil, 1), progress.Reading{}, "")
		h.fix(commits)
		h.pass(domain.StepCheck, step.NewCheckFacts(true, "w2"), "w2")
		if got := h.themeStep(); got != want {
			t.Errorf("受け入れの後の直し（コミット %d 件）の次が %s（欲しいのは %s）", commits, got, want)
		}
	}
}

func TestFixAfterPublishRewritesThePullBodyAfterReview(t *testing.T) {
	h := newHuntLoop(t)
	h.reviewed()
	h.pass(domain.StepAccept, step.NewAcceptFacts([]string{"c1"}, 0), "")
	h.run("r1/t", domain.StepPublish, step.NewPublishFacts("draft", true, "w1", "", true), progress.Reading{}, "")
	h.fix(1)
	h.pass(domain.StepCheck, step.NewCheckFacts(true, "w2"), "w2")
	for _, want := range []domain.StepID{domain.StepReview, domain.StepAccept, domain.StepPublish} {
		if got := h.themeStep(); got != want {
			t.Fatalf("公開の後の直しの次が %s（欲しいのは %s）", got, want)
		}
		switch want {
		case domain.StepReview:
			h.pass(want, step.NewReviewFacts(0, 0), "")
		case domain.StepAccept:
			h.pass(want, step.NewAcceptFacts([]string{"c1"}, 0), "")
		}
	}
}

func (h *huntLoop) retry(lane string) {
	h.at += 1000
	h.entries = append(h.entries, domain.NewInstructionEntry(domain.NewStamp(h.at, 1, lane, 0), domain.Retry))
}

func (h *huntLoop) trip(want domain.GateDecision, facts step.Facts) {
	h.t.Helper()
	h.pass(domain.StepCheck, step.NewCheckFacts(true, "w1"), "w1")
	if v := h.run("r1/t", domain.StepReview, facts, progress.Reading{}, ""); v.Decision() != want {
		h.t.Fatalf("レビューが %s（欲しいのは %s）", v.Decision(), want)
	}
}

func TestRetryCountsReviewTripsFromZero(t *testing.T) {
	medium := step.NewReviewFacts(0, 1)
	h := newHuntLoop(t)
	h.start(huntSlice("a"))
	h.slice("a", domain.GatePass)
	h.trip(domain.GateBack, medium)
	h.fix(1)
	h.trip(domain.GateBack, medium)
	h.fix(1)
	h.trip(domain.GateBack, step.NewReviewFacts(1, 0))
	h.retry("r1/t")
	h.fix(1)
	h.trip(domain.GateBack, medium)
	h.fix(1)
	h.trip(domain.GateBack, medium)
	h.fix(1)
	h.trip(domain.GatePass, medium)
}

func TestFixWithoutCommitsAfterPublishKeepsBothPasses(t *testing.T) {
	h := newHuntLoop(t)
	h.reviewed()
	h.pass(domain.StepAccept, step.NewAcceptFacts([]string{"c1"}, 0), "")
	h.run("r1/t", domain.StepPublish, step.NewPublishFacts("draft", true, "w1", "", true), progress.Reading{}, "")
	h.fix(0)
	h.pass(domain.StepCheck, step.NewCheckFacts(true, "w1"), "w1")
	if got := h.themeStep(); got != domain.StepPublish {
		t.Errorf("公開の後のコミットの無い直しの次が %s（欲しいのは publish）", got)
	}
}

// WHY: スライスの「もう一度」ではテーマのレビューの試行の数が戻らず、往復の数だけ戻すと直す前に止まる
func TestRetryOnASliceKeepsTheThemesReviewTrips(t *testing.T) {
	medium := step.NewReviewFacts(0, 1)
	h := newHuntLoop(t)
	h.start(huntSlice("a"))
	h.slice("a", domain.GatePass)
	h.trip(domain.GateBack, medium)
	h.fix(1)
	h.trip(domain.GateBack, medium)
	h.run("r1/t", domain.StepImplement, step.NewImplementFacts(0, nil, true, 0, true), progress.Reading{}, "")
	h.design(huntSlice("b"))
	h.run("r1/t/b", domain.StepImplement, step.NewImplementFacts(0, nil, true, 0, false), progress.Reading{}, "")
	h.retry("r1/t/b")
	h.slice("b", domain.GatePass)
	h.trip(domain.GatePass, medium)
}

func TestReviewAfterAnOldAcceptRewritesThePullBody(t *testing.T) {
	h := newHuntLoop(t)
	h.reviewed()
	h.run("r1/t", domain.StepAccept, step.NewAcceptFacts(nil, 1), progress.Reading{}, "")
	h.fix(1)
	h.pass(domain.StepCheck, step.NewCheckFacts(true, "w2"), "w2")
	h.token++
	h.at += 1000
	old, err := domain.NewJudgedEntry(domain.NewStamp(h.at, 1, "r1/t", h.token), domain.NewRun(domain.StepAccept, domain.NewTarget("t", ""), 2), domain.GatePass, false, "{}")
	if err != nil {
		t.Fatal(err)
	}
	h.entries = append(h.entries, old)
	h.pass(domain.StepReview, step.NewReviewFacts(0, 0), "")
	if got := h.themeStep(); got != domain.StepAccept {
		t.Errorf("前の版がレビューより先に通した受け入れの後、レビューの次が %s（欲しいのは accept）", got)
	}
}

func TestReviewJudgesEveryMixOfSeverityNamedCriterionAndTrips(t *testing.T) {
	const unmet, severe = "受け入れの条件を満たさない指摘が残っている", "中以上の指摘がある"
	review := domain.NewRun(domain.StepReview, domain.NewTarget("t", ""), 1)
	for trips := 0; trips < 4; trips++ {
		h := newHuntLoop(t)
		h.start(huntSlice("a"))
		h.slice("a", domain.GatePass)
		for n := 0; n < trips; n++ {
			if n > 0 {
				h.fix(1)
			}
			h.trip(domain.GateBack, step.NewReviewFacts(1, 0))
		}
		for mix := 0; mix < 8; mix++ {
			high, medium, named := mix&1, mix>>1&1, mix>>2&1
			v := step.Judge(review, h.fold(), step.NewReviewFacts(high, medium).WithNamed(named))
			want, why := domain.GatePass, ""
			switch {
			case named > 0:
				want, why = domain.GateBack, unmet
			case high > 0 || medium > 0 && trips < 2:
				want, why = domain.GateBack, severe
			}
			if v.Decision() != want || v.Why() != why {
				t.Errorf("往復 %d 回・高 %d・中 %d・名指し %d: %s %q", trips, high, medium, named, v.Decision(), v.Why())
			}
		}
	}
}

func TestNamedFindingsNeverPassAndStopAtTheReviewTries(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		h := newHuntLoop(t)
		h.start(huntSlice("a"))
		h.slice("a", domain.GatePass)
		backs := 0
		for i := 0; i < 60; i++ {
			switch id := h.themeStep(); id {
			case domain.StepImplement:
				h.fix(1)
			case domain.StepCheck:
				h.pass(id, step.NewCheckFacts(true, "w1"), "w1")
			case domain.StepReview:
				named := rapid.IntRange(0, 1).Draw(r, "named")
				facts := step.NewReviewFacts(rapid.IntRange(0, 1).Draw(r, "high"), max(named, rapid.IntRange(0, 1).Draw(r, "medium"))).WithNamed(named)
				d := h.run("r1/t", id, facts, progress.Reading{}, "").Decision()
				if d == domain.GatePass {
					if named > 0 {
						r.Fatal("条件を名指しした指摘が残るレビューが通った")
					}
					return
				}
				if backs++; backs > 3 {
					r.Fatalf("「もう一度」の間のレビューの差し戻しが %d 回", backs)
				}
			case "":
				if backs != 3 {
					r.Fatalf("差し戻し %d 回で、起こせるステップが無い", backs)
				}
				h.retry("r1/t")
				backs = 0
				continue
			default:
				r.Fatalf("思わぬステップ %s", id)
			}
			if rapid.IntRange(0, 9).Draw(r, "retry") == 0 {
				h.retry("r1/t")
				backs = 0
			}
		}
	})
}

func TestNamedFindingsThatRemainHitTheRunnerLimitAndRetryCountsFromZero(t *testing.T) {
	named, medium := step.NewReviewFacts(0, 1).WithNamed(1), step.NewReviewFacts(0, 1)
	limits := domain.DefaultLimits()
	for _, row := range step.Table() {
		limits = limits.WithStep(row.ID(), row.Tries(), domain.Hour)
	}
	rec := domain.NewRecord()
	h := newHuntLoop(t)
	h.start(huntSlice("a"))
	h.slice("a", domain.GatePass)
	for n := 0; n < 3; n++ {
		if _, hit := limits.Reached(rec.Lane("r1/t"), domain.StepReview); hit {
			t.Fatalf("%d 回の差し戻しでランナーの上限に当たった", n)
		}
		h.trip(domain.GateBack, named)
		run := domain.NewRun(domain.StepReview, domain.NewTarget("t", ""), 1)
		stamp := domain.NewStamp(h.at, 1, "r1/t", int64(n+1))
		ended, err := domain.NewJudgedEntry(stamp, run, domain.GateBack, false, "{}")
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range []domain.Entry{domain.NewIssuedEntry(stamp, run, stamp.At().Add(domain.Hour)), ended} {
			if rec, err = rec.Apply(e); err != nil {
				t.Fatal(err)
			}
		}
		h.fix(1)
	}
	if _, hit := limits.Reached(rec.Lane("r1/t"), domain.StepReview); !hit {
		t.Fatal("3回の差し戻しの後、ランナーの上限に当たらない")
	}
	h.pass(domain.StepCheck, step.NewCheckFacts(true, "w1"), "w1")
	if got := h.themeStep(); got != "" {
		t.Fatalf("3回の差し戻しの後に %s を起こせる", got)
	}
	h.retry("r1/t")
	if v := h.run("r1/t", domain.StepReview, medium, progress.Reading{}, ""); v.Decision() != domain.GateBack {
		t.Fatalf("「もう一度」の後の1回目の中が %s", v.Decision())
	}
	h.fix(1)
	h.trip(domain.GateBack, medium)
	h.fix(1)
	h.trip(domain.GatePass, medium)
}

// WHY: 進みの畳みの値で確かめると、合格の外し方の誤りを見逃すので、記録の並びから別に数える
func TestPublishOnlyShowsReviewedAndAcceptedCommits(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		h := newHuntLoop(t)
		h.start(huntSlice("a"))
		h.slice("a", domain.GatePass)
		reviewed, accepted, backs := false, false, 0
		for i := 0; i < 60; i++ {
			switch id := h.themeStep(); id {
			case "":
				return
			case domain.StepImplement:
				commits := rapid.IntRange(0, 2).Draw(r, "commits")
				h.fix(commits)
				if commits > 0 {
					reviewed, accepted = false, false
				}
			case domain.StepCheck:
				tree := rapid.SampledFrom([]string{"w1", "w2"}).Draw(r, "tree")
				h.run("r1/t", id, step.NewCheckFacts(rapid.IntRange(0, 3).Draw(r, "check") > 0, tree), progress.Reading{}, tree)
			case domain.StepReview:
				if reviewed {
					r.Fatal("もう見たコミットを、レビューがもう一度見る")
				}
				medium := rapid.IntRange(0, 1).Draw(r, "medium")
				d := h.run("r1/t", id, step.NewReviewFacts(0, medium), progress.Reading{}, "").Decision()
				if want := medium == 0 || backs >= 2; (d == domain.GatePass) != want {
					r.Fatalf("戻り %d 回の後の中の指摘 %d 件で %s", backs, medium, d)
				}
				if reviewed = d == domain.GatePass; !reviewed {
					backs++
				}
			case domain.StepAccept:
				if !reviewed || accepted {
					r.Fatalf("受け入れの確かめを、レビューが見る前か、通った後にもう一度起こせる（レビュー %v・受け入れ %v）", reviewed, accepted)
				}
				accepted = h.run("r1/t", id, step.NewAcceptFacts([]string{"c1"}, rapid.IntRange(0, 1).Draw(r, "unmet")), progress.Reading{}, "").Decision() == domain.GatePass
			case domain.StepPublish:
				if !reviewed || !accepted {
					r.Fatalf("最後のコミットを見ていない物があるのに、PR の公開を起こせる（レビュー %v・受け入れ %v）", reviewed, accepted)
				}
				if rapid.Bool().Draw(r, "publish") {
					return
				}
				h.run("r1/t", id, step.NewPublishFacts("draft", true, "w1", "", true), progress.Reading{}, "")
			default:
				r.Fatalf("思わぬステップ %s", id)
			}
			if rapid.IntRange(0, 9).Draw(r, "retry") == 0 {
				h.retry("r1/t")
				backs = 0
			}
		}
	})
}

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

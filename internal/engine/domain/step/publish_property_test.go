//declscope:core

package step_test

import (
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/progress"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/step"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func drawPublish(r *rapid.T) func(state string) step.Verdict {
	trees := []string{"", "w1", "w2"}
	checked := rapid.SampledFrom(trees).Draw(r, "checked")
	now := rapid.SampledFrom(trees).Draw(r, "now")
	head := rapid.Bool().Draw(r, "head")
	refused := rapid.SampledFrom([]string{"", "断り"}).Draw(r, "refused")
	conflict := rapid.Bool().Draw(r, "conflict")
	why := rapid.SampledFrom([]string{"", step.WhyCI, step.WhyPrePublish}).Draw(r, "back")
	slice := rapid.SampledFrom([]string{"", "main-1"}).Draw(r, "slice")
	entries := []domain.Entry{domain.NewLoopStartedEntry(1, "t", "d", 1)}
	if checked != "" {
		ended, err := domain.NewJudgedEntry(domain.NewStamp(1, 1, "r1/t", 1), domain.NewRun(domain.StepCheck, domain.NewTarget("t", ""), 1), domain.GatePass, false, "{}")
		if err != nil {
			r.Fatal(err)
		}
		entries = append(entries, domain.NewCheckRanEntry(domain.NewStamp(1, 1, "r1/t", 1), "go", checked, true, 1, ""), ended)
	}
	p := progress.FoldWith(entries, nil)
	run := domain.NewRun(domain.StepPublish, domain.NewTarget("t", slice), 1)
	return func(state string) step.Verdict {
		facts := step.NewPublishFacts(state, head, now, refused, conflict)
		if why != "" {
			facts = facts.WithBack(why)
		}
		return step.Judge(run, p, facts)
	}
}

func TestAnUndraftedPullIsNotSentBackToAFixByPublish(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		judge := drawPublish(r)
		open, draft := judge("open"), judge("draft")
		if (open.Decision() == domain.GateBack) != (open.Why() == "main の取り込みで衝突した") {
			r.Fatalf("open %+v", open)
		}
		if open.Decision() != draft.Decision() && draft.Decision() != domain.GateBack {
			r.Fatalf("draft %+v・open %+v", draft, open)
		}
	})
}

func TestAFailedCheckGoesBackUnlessThePullWasLastSeenUndrafted(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		last := ""
		states := rapid.SliceOf(rapid.SampledFrom([]string{"", "draft", "open"})).Draw(r, "states")
		entries := make([]domain.Entry, 0, 1+len(states))
		entries = append(entries, domain.NewLoopStartedEntry(1, "t", "d", 1))
		for i, state := range states {
			slice := rapid.SampledFrom([]string{"", "main-1"}).Draw(r, "lane")
			lane := "r1/t"
			if slice != "" {
				lane += "/" + slice
			}
			decision := rapid.SampledFrom([]domain.GateDecision{domain.GatePass, domain.GateRedo, domain.GateBack}).Draw(r, "decision")
			ended, err := domain.NewJudgedEntry(domain.NewStamp(1, 1, lane, int64(i+1)), domain.NewRun(domain.StepPublish, domain.NewTarget("t", slice), 1), decision, false, state)
			if err != nil {
				r.Fatal(err)
			}
			entries = append(entries, ended)
			if state != "" {
				last = state
			}
		}
		p := progress.FoldWith(entries, func(e domain.Entry) progress.Reading { return progress.NewPublishReading("", "", e.StepResult()) })
		check := domain.NewRun(domain.StepCheck, domain.NewTarget("t", rapid.SampledFrom([]string{"", "main-1"}).Draw(r, "checked")), 1)
		want := domain.GateBack
		if last == "open" {
			want = domain.GateRedo
		}
		if v := step.Judge(check, p, step.NewCheckFacts(false, "w1")); v.Decision() != want {
			r.Fatalf("最後に聞いた状態 %q で %+v", last, v)
		}
	})
}

func TestAPullAPersonFinishedPassesWhateverElseHappened(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		judge := drawPublish(r)
		state := rapid.SampledFrom([]string{"merged", "closed"}).Draw(r, "state")
		if v := judge(state); v.Decision() != domain.GatePass || !v.Closes() {
			r.Fatalf("%s: %+v", state, v)
		}
	})
}

func TestAnOpenPullIsJudgedLikeADraft(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		judge := drawPublish(r)
		if draft, open := judge("draft"), judge("open"); draft != open && (draft.Decision() != domain.GateBack || open.Decision() != domain.GateRedo) {
			r.Fatalf("draft %+v・open %+v", draft, open)
		}
	})
}

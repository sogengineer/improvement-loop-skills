//declscope:core

package wrap

import (
	"context"
	"errors"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/step"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func TestANewWorktreeIsMadeOnlyWhenTheMeasuredSpaceReachesTheLimit(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		row := rapid.SampledFrom(step.Table()).Draw(rt, "row")
		limit := rapid.OneOf(rapid.Just(int64(0)), rapid.Int64Range(1, 1<<50)).Draw(rt, "limit")
		free := max(0, limit+rapid.SampledFrom([]int64{-1 << 40, -1, 0, 1, 1 << 40}).Draw(rt, "gap"))
		unmeasured, exists := rapid.Bool().Draw(rt, "unmeasured"), rapid.Bool().Draw(rt, "exists")
		r := newRig(nil, &result.Step{}, nil)
		r.deps.MinFree, r.wt.free = limit, free
		if unmeasured {
			r.wt.freeErr = errors.New("/Users/someone/wt を測れない")
		}
		o := orderFor(row.ID())
		r.wt.saved = map[string]bool{o.Cwd + ":.git": exists}
		if err := Run(context.Background(), r.deps, o); err != nil {
			rt.Fatal(err)
		}
		got := r.out.wrote[o.ResultPath]
		short := limit != 0 && row.Target() != step.PerRound && !exists && (unmeasured || free < limit)
		if held := got.Usage.Missing() == domain.NotStartedUsage; held != short {
			rt.Fatalf("%s 空き %d・下限 %d・測れない %v・今ある %v なのに、止めた=%v", row.ID(), free, limit, unmeasured, exists, held)
		}
		if !short {
			return
		}
		if len(r.wt.prepared) != 0 || r.ag.calls != 0 || len(r.chk.ran) != 0 || len(got.Result.Questions) != 1 {
			rt.Fatalf("止めたのに作業の場所 %v・エージェント %d 回・検査 %v・問い %+v", r.wt.prepared, r.ag.calls, r.chk.ran, got.Result.Questions)
		}
		if q := got.Result.Questions[0]; strings.Contains(q.Title+q.Premise+q.Why, "/") || q.Choices[0].Label != "もう一度" {
			rt.Fatalf("問いにパスがあるか、「もう一度」が無い: %+v", q)
		}
	})
}

func TestTheSpaceQuestionDoesNotRoundTheFreeSpaceUpToTheLimit(t *testing.T) {
	for want, q := range map[string]result.Question{
		"空きは 19.9GB で、下限の 20GB ":    askSpace("", 19_990_000_000, 20_000_000_000, nil),
		"空きは 20.4GB で、下限の 20.45GB ": askSpace("", 20_449_000_000, 20_450_000_000, nil),
	} {
		if !strings.Contains(q.Premise, want) {
			t.Errorf("足りないのに、下限と同じ空きに見える: %s", q.Premise)
		}
	}
}

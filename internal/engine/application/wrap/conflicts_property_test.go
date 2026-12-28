//declscope:core

package wrap

import (
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func TestAConflictedSliceKeepsPassingTheConflictToEveryBriefUntilTheMergePasses(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		files := rapid.SliceOfN(rapid.StringMatching(`[a-z]{1,6}\.go`), 1, 3).Draw(rt, "files")
		runs := rapid.IntRange(1, 4).Draw(rt, "runs")
		r := newRig(nil, &result.Step{Implement: &result.Implement{}}, nil)
		var seen [][]string
		r.deps.RenderBrief = func(_ domain.StepID, in BriefInputs) (string, error) {
			seen = append(seen, in.Conflicts)
			return "依頼文", nil
		}
		o := orderFor(domain.StepImplement)
		o.Slice = "s1"
		r.wt.conflicts = map[string][]string{"/w<-main": files}
		for i := 0; i < runs; i++ {
			got := mustRun(t, r, o)
			if impl := got.Result.Implement; impl.Merged || strings.Join(seen[i], ",") != strings.Join(files, ",") {
				rt.Fatalf("%d 回目: 衝突が続いているのに依頼文に衝突 %v・取り込めた %v", i+1, seen[i], impl.Merged)
			}
		}
		r.wt.conflicts = nil
		got := mustRun(t, r, o)
		if len(seen[runs]) != 0 || !got.Result.Implement.Merged {
			rt.Fatalf("取り込みが通った後も衝突を渡した: %v", seen[runs])
		}
	})
}

//declscope:core

package wrap

import (
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func TestPublishReportsTheMainHeadItMergedEvenIfMainMovesWhilePublishing(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		merged := rapid.StringMatching(`[a-f0-9]{6}`).Draw(rt, "merged")
		later := rapid.StringMatching(`[a-f0-9]{6}`).Filter(func(s string) bool { return s != merged }).Draw(rt, "later")
		r := newRig(checkedOn("tree0"), nil, nil)
		r.wt.revs["main"] = merged
		r.pub.onPublish = func() { r.wt.revs["main"] = later }
		got := mustRun(t, r, orderFor(domain.StepPublish))
		if !r.wt.merged["/w<-"+merged] || got.Result.Publish.MainHead != merged {
			rt.Fatalf("取り込んだ %v・結果の main の先頭 %q（取り込んだのは %q）", r.wt.merged, got.Result.Publish.MainHead, merged)
		}
	})
}

func TestAnImplementThatResolvesTheMainConflictReportsNoConflict(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		files := rapid.SliceOfN(rapid.StringMatching(`[a-z]{1,6}\.go`), 1, 3).Draw(rt, "files")
		resolves := rapid.Bool().Draw(rt, "resolves")
		slice := rapid.SampledFrom([]string{"", "main-1"}).Draw(rt, "slice")
		r := newRig(nil, &result.Step{Implement: &result.Implement{}}, nil)
		r.wt.conflicts = map[string][]string{"/w<-main": files}
		r.ag.onRun = func() {
			if resolves {
				r.wt.conflicts = nil
			}
		}
		o := orderFor(domain.StepImplement)
		o.Slice = slice
		impl := mustRun(t, r, o).Result.Implement
		if resolves != (len(impl.Conflicts) == 0 && impl.Merged) {
			rt.Fatalf("解いた %v・結果の衝突 %v・取り込めた %v", resolves, impl.Conflicts, impl.Merged)
		}
	})
}

func TestASliceJoinsTheThemeOnlyWhenEverythingItBringsIsDeclared(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		universe := []string{"a.go", "b.go", "c.go"}
		declared := rapid.SliceOfDistinct(rapid.SampledFrom(universe), rapid.ID[string]).Draw(rt, "declared")
		r := newRig(nil, &result.Step{Implement: &result.Implement{}}, nil)
		r.deps.Declared = func([]domain.Entry, int, string, string) []string { return declared }
		o := orderFor(domain.StepImplement)
		o.Slice = "s1"
		base := "tree(" + ThemeBranch(o) + "+main)"
		brought := map[string]bool{}
		for attempt := 0; attempt < 3; attempt++ {
			touched := rapid.SliceOfNDistinct(rapid.SampledFrom(universe), 1, 3, rapid.ID[string]).Draw(rt, "touched")
			for _, f := range touched {
				brought[f] = true
			}
			all := make([]string, 0, len(brought))
			for f := range brought {
				all = append(all, f)
			}
			r.wt.changed = map[string][]string{"head0": touched, base: all}
			mustRun(t, r, o)
			inside := true
			for _, f := range all {
				inside = inside && strings.Contains(" "+strings.Join(declared, " ")+" ", " "+f+" ")
			}
			if joined := r.wt.merged["/theme/"+ThemeBranch(o)+"<-"+SliceBranch(o)]; joined != inside {
				rt.Fatalf("%d 回目: 持ち込む %v・宣言 %v・取り込んだ %v", attempt+1, all, declared, joined)
			}
			if inside {
				return
			}
		}
	})
}

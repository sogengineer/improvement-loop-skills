//declscope:core

package wrap

import (
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func TestLedgerPSlice16(t *testing.T) {
	t.Log("P-SLICE-16")
	rapid.Check(t, func(rt *rapid.T) {
		r := newRig(nil, &result.Step{Implement: &result.Implement{}}, nil)
		r.deps.Declared = func([]domain.Entry, int, string, string) []string { return []string{"a.go", "golden/"} }
		o := orderFor(domain.StepImplement)
		o.Slice = "s1"
		brought := rapid.SliceOfNDistinct(rapid.SampledFrom([]string{"a.go", "golden/x.json", "golden/deep/y.json", "golden2/x.json", "golden"}), 1, 4, rapid.ID[string]).Draw(rt, "brought")
		r.wt.changed = map[string][]string{"tree(" + ThemeBranch(o) + "+main)": brought}
		inside := true
		for _, f := range brought {
			inside = inside && (f == "a.go" || strings.HasPrefix(f, "golden/"))
		}
		impl := mustRun(t, r, o).Result.Implement
		if joined := r.wt.merged["/theme/"+ThemeBranch(o)+"<-"+SliceBranch(o)]; joined != inside || impl.Merged != inside {
			rt.Fatalf("持ち込む %v: 取り込んだ %v・結果 %v", brought, joined, impl.Merged)
		}
	})
}

//declscope:core

package wrap

import (
	"regexp"
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/progress"
)

var refSafe = regexp.MustCompile(`^feature/[A-Za-z0-9_-]+$`)

func TestDistinctLanesGetDistinctSafeBranches(t *testing.T) {
	name := rapid.SampledFrom([]string{"a", "b", "a-b", "b-c", "検索", "通知", "a b", "a.b", "a..b", "x_y"})
	rapid.Check(t, func(rt *rapid.T) {
		one := shape.Order{Round: rapid.IntRange(1, 2).Draw(rt, "r1"), Theme: name.Draw(rt, "t1"), Slice: rapid.SampledFrom([]string{"", "b", "c", "main-1"}).Draw(rt, "s1")}
		two := shape.Order{Round: rapid.IntRange(1, 2).Draw(rt, "r2"), Theme: name.Draw(rt, "t2"), Slice: rapid.SampledFrom([]string{"", "b", "c", "main-1"}).Draw(rt, "s2")}
		branch := func(o shape.Order) string {
			if o.Slice == "" {
				return ThemeBranch(o)
			}
			return SliceBranch(o)
		}
		same := one.Round == two.Round && one.Theme == two.Theme && one.Slice == two.Slice
		if !same && branch(one) == branch(two) {
			rt.Fatalf("%+v と %+v が同じブランチ %s", one, two, branch(one))
		}
		lane := func(o shape.Order) string {
			if o.Slice == "" {
				return progress.ThemeLane(o.Round, o.Theme)
			}
			return progress.SliceLane(o.Round, o.Theme, o.Slice)
		}
		if !same && LaneName(lane(one)) == LaneName(lane(two)) {
			rt.Fatalf("%+v と %+v が同じ入力・結果のファイルの名 %s", one, two, LaneName(lane(one)))
		}
		if !refSafe.MatchString(branch(one)) {
			rt.Fatalf("使えない字を含む %s", branch(one))
		}
	})
}

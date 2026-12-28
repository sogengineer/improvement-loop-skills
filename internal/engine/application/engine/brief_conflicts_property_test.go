//declscope:core

package engine

import (
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
)

func TestTheImplementBriefNamesEveryConflictedFileAndHasNoSectionWithoutOne(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		conflicts := rapid.SliceOfN(rapid.StringMatching(`[a-z]{1,6}\.go`), 0, 4).Draw(rt, "conflicts")
		slice := rapid.SampledFrom([]string{"", "s1"}).Draw(rt, "slice")
		o := shape.Order{Round: 1, Lane: "r1/t", Theme: "t", Slice: slice, Step: "implement", Attempt: 1}
		text := task(wrap.BriefInputs{Order: o, Conflicts: conflicts})
		has := strings.Contains(text, "取り込みで衝突したファイル")
		if has != (len(conflicts) > 0) {
			rt.Fatalf("衝突 %v なのに節が %v: %q", conflicts, has, text)
		}
		for _, f := range conflicts {
			if !strings.Contains(text, f) {
				rt.Fatalf("衝突したファイル %s が依頼文に無い: %q", f, text)
			}
		}
	})
}

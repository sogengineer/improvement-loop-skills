//declscope:core

package boardview

import (
	"slices"

	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

type order struct {
	lane    string
	at      domain.Instant
	files   []string
	merging bool
	number  int
}

func mergeWait(t theme, prs []PR) order {
	o := order{lane: t.lane, at: t.publishedAt, files: t.files}
	if len(prs) > 0 {
		o.merging = prs[0].Checks != checksPassed
		if prs[0].Number != nil {
			o.number = *prs[0].Number
		}
	}
	return o
}

// WHY: 同じファイルを触る PR を先に並べると、後の PR が衝突するので後回しにする
func mergeOrder(themes []Theme, passed []order) {
	slices.SortStableFunc(passed, func(a, b order) int { return int(a.at - b.at) })
	var placed []order
	after := map[string][]order{}
	for _, merging := range []bool{false, true} {
		var later []order
		for _, o := range passed {
			switch {
			case o.merging != merging:
			case len(mergeClash(placed, o)) > 0:
				later = append(later, o)
			default:
				placed = append(placed, o)
			}
		}
		for _, o := range later {
			after[o.lane] = mergeClash(placed, o)
			placed = append(placed, o)
		}
	}
	for i := range themes {
		n := slices.IndexFunc(placed, func(o order) bool { return o.lane == themes[i].Lane })
		if n < 0 || len(themes[i].PRs) == 0 {
			continue
		}
		position, pr := n+1, &themes[i].PRs[0]
		pr.Order = &position
		for _, first := range after[placed[n].lane] {
			if first.number != 0 {
				pr.After = append(pr.After, first.number)
			}
		}
	}
}

func mergeClash(placed []order, o order) []order {
	var out []order
	for _, p := range placed {
		if slices.ContainsFunc(o.files, func(f string) bool { return slices.Contains(p.files, f) }) {
			out = append(out, p)
		}
	}
	return out
}

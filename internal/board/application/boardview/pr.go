//declscope:core

package boardview

import (
	"strconv"

	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func (s folded) prs(t theme) []PR {
	if t.publish == nil {
		return []PR{}
	}
	out := PR{State: t.publish.State, Checks: checksPassed, After: []int{}}
	if n := t.publish.Number; n != 0 {
		out.Number = &n
		if s.snap.PullBase != "" {
			url := s.snap.PullBase + "/pull/" + strconv.Itoa(n)
			out.URL = &url
		}
	}
	for _, l := range t.lanes {
		main := domain.ThemeMainLane(l.Name())
		switch {
		case l.State() == domain.Escalated && (main || l.Run().Step() == domain.StepPublish):
			out.Checks = checksFailed
			return []PR{out}
		case main && l.State() != domain.Closed:
			out.Checks = checksMerging
		}
	}
	return []PR{out}
}

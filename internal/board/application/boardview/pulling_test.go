//declscope:core

package boardview_test

import (
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardview"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func TestAThemeIsPullingWhileTheMainLaneIsNotSettledAndTheRunnerRuns(t *testing.T) {
	const main = "r1/甲/" + domain.ThemeMainPrefix + "1"
	for name, one := range map[string]struct {
		after func(r *record)
		held  bool
		want  bool
	}{
		"取り込みの前":      {func(*record) {}, true, false},
		"動いている":       {func(r *record) { r.issue(main, domain.StepImplement) }, true, true},
		"間にいる":        {func(r *record) { r.run(main, domain.StepImplement, 1, domain.GateBack, result.Step{}) }, true, true},
		"終わった":        {func(r *record) { r.run(main, domain.StepPublish, 1, domain.GatePass, result.Step{}) }, true, false},
		"エスカレーション":    {func(r *record) { escalate(r, main) }, true, false},
		"ランナーが止まっている": {func(r *record) { r.issue(main, domain.StepImplement) }, false, false},
	} {
		r := newRecord(t, 1)
		r.intake("r1", "甲")
		r.run("r1/甲", domain.StepPublish, 1, domain.GatePass, result.Step{Publish: &result.Publish{Number: 7, State: "open"}})
		one.after(r)
		got := themeOf(t, r.view(boardview.Snapshot{Held: one.held}), "甲")
		if got.Pulling != one.want || !got.AwaitsMerge() && got.State != "escalated" {
			t.Errorf("%s: pulling=%v state=%s", name, got.Pulling, got.State)
		}
	}
}

func escalate(r *record, lane string) {
	r.t.Helper()
	r.run(lane, domain.StepImplement, 1, domain.GateBack, result.Step{})
	l := r.rec.Lane(lane)
	if !r.add(domain.NewEscalatedEntry(r.stamp(lane, l.Token()), domain.LimitReached, domain.ReplyRecorded, 1)) {
		r.t.Fatalf("エスカレーションを記録に積めない: %s", lane)
	}
}

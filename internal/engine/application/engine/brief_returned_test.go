//declscope:core

package engine

import (
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

// WHY: main の取り込みのレーンはスライスの形の対象を持つので、PR の公開から戻された直しがスライスの実装の文になると、戻された理由が渡らない
func TestAFixReturnedFromPublishReadsTheSameOnTheThemeAndTheMainLane(t *testing.T) {
	for _, c := range []struct{ refused, want string }{
		{wrap.CIRefusal + "check", "CI の落ちの直し"},
		{wrap.PrePublishRefusal + "落ちた", "PR の前の検査の後の直し"},
		{wrap.ConflictRefusal + "a.go", conflictTask},
	} {
		for _, slice := range []string{"", "main-1"} {
			lane := movedThemeLane
			if slice != "" {
				lane += "/" + slice
			}
			raw, err := encodeResult(&result.Step{Publish: &result.Publish{Refused: c.refused}})
			if err != nil {
				t.Fatal(err)
			}
			back, err := domain.NewJudgedEntry(domain.NewStamp(1, 1, lane, 1), domain.NewRun(domain.StepPublish, domain.NewTarget("t", slice), 1), domain.GateBack, false, raw)
			if err != nil {
				t.Fatal(err)
			}
			got := task(wrap.BriefInputs{Order: shape.Order{Round: 1, Lane: lane, Theme: "t", Slice: slice, Step: domain.StepImplement}, Entries: []domain.Entry{back}})
			if !strings.HasPrefix(got, c.want) || !strings.Contains(got, c.refused) || strings.Contains(got, "スライス main-") {
				t.Errorf("レーン %s・%q で戻された直しの仕事: %q", lane, c.refused, got)
			}
		}
	}
}

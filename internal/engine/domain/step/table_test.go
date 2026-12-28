package step

import (
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func TestTableHasEveryStepOnceInOrder(t *testing.T) {
	ids := domain.StepIDs()
	rows := Table()
	if len(rows) != len(ids) {
		t.Fatalf("表は %d 行、ステップの id は %d", len(rows), len(ids))
	}
	seen := map[domain.StepID]int{}
	for i, r := range rows {
		if r.ID() != ids[i] {
			t.Errorf("%d 行目は %s。id の並びでは %s", i, r.ID(), ids[i])
		}
		seen[r.ID()] = i
		if r.Tries() <= 0 || r.LeaseMinutes() <= 0 {
			t.Errorf("%s に試行かリースの上限が無い", r.ID())
		}
		if (r.Actor() == ByAgent) != (r.Template() != "") {
			t.Errorf("%s: 雛形を持つのは、エージェントが仕事をするステップだけ", r.ID())
		}
	}
	for i, r := range rows {
		if r.Back() == "" {
			continue
		}
		if at, ok := seen[r.Back()]; !ok || at >= i {
			t.Errorf("%s の戻る先 %s が、表のそれより前に無い", r.ID(), r.Back())
		}
	}
}

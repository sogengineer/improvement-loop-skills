//declscope:namespace templates

package templates

import (
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/engine"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func implementRulesBrief(t *testing.T, id domain.StepID, in wrap.BriefInputs) string {
	in.Order.Loop, in.Order.Round, in.Order.Theme, in.Order.Step, in.Order.Attempt = "/loop", 1, "t", id, 1
	text, err := engine.NewBriefs(New(), "").Render(id, in)
	if err != nil {
		t.Fatal(err)
	}
	return text
}

// WHY: 衝突はマージコミットの中で解くので、取り込みを禁じる文が残ると仕事ができない
func TestAConflictBriefAllowsTheLocalMergeItAsksFor(t *testing.T) {
	for slice, lane := range map[string]string{"": "r1/t", "s1": "r1/t/s1", "main-1": "r1/t/main-1"} {
		got := implementRulesBrief(t, domain.StepImplement, wrap.BriefInputs{Order: shape.Order{Slice: slice, Lane: lane}, Conflicts: []string{"a.go"}})
		if strings.Contains(got, "マージはしない。") && !strings.Contains(got, "PR のマージはしない。") || !strings.Contains(got, "`git merge` を使って main") {
			t.Errorf("レーン %s: %q", lane, got)
		}
		if theme := strings.Contains(got, "テーマのブランチ feature/"); theme != (slice != "") {
			t.Errorf("レーン %s の取り込む元: %q", lane, got)
		}
	}
}

func TestOnlyARealSliceBriefIsBoundToItsFiles(t *testing.T) {
	for slice, lane := range map[string]string{"": "r1/t", "main-1": "r1/t/main-1", "s1": "r1/t/s1"} {
		got := implementRulesBrief(t, domain.StepImplement, wrap.BriefInputs{Order: shape.Order{Slice: slice, Lane: lane}})
		real := slice == "s1"
		for _, want := range []struct {
			text  string
			there bool
		}{
			{"このスライス", real},
			{"・スライス s1・", real},
			{"スライス main-", false},
			{"触るのは、この直しに要るファイルだけ", !real},
			{"受け入れの条件を全部満たす。", true},
		} {
			if strings.Contains(got, want.text) != want.there {
				t.Errorf("レーン %s に %q が %t でない: %q", lane, want.text, want.there, got)
			}
		}
	}
}

// WHY: 実装の通過判定は files の外を断るので、テストも files に書かせる
func TestTheTestFilesAreDeclaredInFiles(t *testing.T) {
	for id, want := range map[domain.StepID]string{
		domain.StepDesign:    "足す・直すテストのファイルも files に書く",
		domain.StepImplement: "テストも files にある物だけ",
	} {
		got := implementRulesBrief(t, id, wrap.BriefInputs{Order: shape.Order{Lane: "r1/t/s1", Slice: "s1"}})
		if !strings.Contains(got, want) || strings.Contains(got, "要るテストだけ") {
			t.Errorf("%s: %q", id, got)
		}
	}
}

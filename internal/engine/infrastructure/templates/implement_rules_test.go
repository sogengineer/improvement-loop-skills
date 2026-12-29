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

// WHY: 低の指摘は直しに回らないので、条件を満たさない物が低で通ると、受け入れの確かめで同じ理由で戻る
func TestAnUnmetConditionIsNeverALowFinding(t *testing.T) {
	got := implementRulesBrief(t, domain.StepReview, wrap.BriefInputs{Order: shape.Order{Lane: "r1/t"}})
	_, medium, _ := strings.Cut(got, "- medium: ")
	medium, low, _ := strings.Cut(medium, "\n")
	low, _, _ = strings.Cut(strings.TrimSpace(low), "\n")
	if !strings.Contains(medium, "受け入れの条件か「人の追加の指定」を満たさない") || !strings.HasPrefix(low, "- low: 上のどれにも当たらない") || !strings.Contains(low, "がその入力を名指ししているなら、medium 以上") {
		t.Errorf("中の決め方 %q・低の決め方 %q", medium, low)
	}
}

func TestTheImplementerRunsTheLintOfTheTouchedFilesBeforeCommitting(t *testing.T) {
	for slice, lane := range map[string]string{"": "r1/t", "s1": "r1/t/s1"} {
		got := implementRulesBrief(t, domain.StepImplement, wrap.BriefInputs{Order: shape.Order{Slice: slice, Lane: lane}})
		if !strings.Contains(got, "\n- コミットの前に、触った所に関係するテストと、触ったファイルに掛かる lint・整形（") || !strings.Contains(got, "全体の検査は、エンジンが回す") {
			t.Errorf("レーン %s: %q", lane, got)
		}
	}
}

// WHY: 作りを替えてよいと書いた仕事が、設計に無い直しを禁じる文に負けると、また穴を1つずつ塞ぐ
func TestTheTaskOfAFixOutranksTheBanOnWorkOutsideTheDesign(t *testing.T) {
	got := implementRulesBrief(t, domain.StepImplement, wrap.BriefInputs{Order: shape.Order{Lane: "r1/t"}})
	if !strings.Contains(got, "## 今回の仕事\n") || !strings.Contains(got, "「今回の仕事」に書いてある物のほかは、設計に無い直し") {
		t.Errorf("%q", got)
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

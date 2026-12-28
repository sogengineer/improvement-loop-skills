//go:build unix

//declscope:namespace real

package scenario

import (
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/scenario/script"
)

func TestScenarioRealRefusedRepliesAndTheWordsOfARetryReachTheNextAgents(t *testing.T) {
	t.Parallel()
	w := realRunnerWorld(t)
	sys, ok := w.sys.(realRunnerSystem)
	if !ok {
		t.Fatal("本物の系でない")
	}
	w.rule(string(domain.StepDesign), script.DoRefuse, 1, 2, 3)
	runner := w.startRunner(false)
	w.until("形の違う返答が続いて、テーマが人を待つ", realLimit, func() bool { return w.laneState(flowThemeLane) == "escalated" })
	const words = "保存の形は変えない"
	sys.run(w, "runner", "instruct", "--config", sys.config, "--lane", flowThemeLane, "--text", words, "retry")
	w.until("「もう一度」の後に PR まで進む", realLimit, func() bool { return len(w.pullRequests()) == 1 })

	designs := w.briefs(domain.StepDesign)
	if len(designs) != 4 {
		t.Fatalf("設計を %d 回起こした（断られた3回と、もう一度の1回のはず）", len(designs))
	}
	for i, brief := range designs {
		if got := strings.Contains(brief, "返答の形を忘れた") && strings.Contains(brief, "断られた理由:\n- "); got != (i > 0) {
			t.Errorf("設計の %d 回目の依頼文に、前の返答があるか %v", i+1, got)
		}
		if got := strings.Contains(brief, words); got != (i == 3) {
			t.Errorf("設計の %d 回目の依頼文に、人の決めたことがあるか %v", i+1, got)
		}
	}
	for _, step := range []domain.StepID{domain.StepImplement, domain.StepReview, domain.StepAccept} {
		if len(w.briefs(step)) == 0 {
			t.Errorf("%s を1回も起こしていない", step)
		}
		for _, brief := range w.briefs(step) {
			if !strings.Contains(brief, words) || strings.Contains(brief, "返答の形を忘れた") {
				t.Errorf("%s の依頼文に、人の決めたことが無いか、設計の断られた返答がある:\n%s", step, brief)
			}
		}
	}
	if code := w.haltRunner(runner); code != 0 {
		t.Fatalf("止めたランナーの終了コード %d", code)
	}
}

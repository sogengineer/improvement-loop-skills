//go:build unix

//declscope:namespace human

package scenario

import (
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/scenario/script"
)

func TestScenarioAnswerSurvivesRunnerCrashes(t *testing.T) {
	t.Parallel()
	humanAnswerSurvivesRunnerCrashes(t, worldNew(t))
}

//declscope:shared
func humanAnswerSurvivesRunnerCrashes(t *testing.T, w *world) {
	w.rule(string(domain.StepDesign), script.DoAsk, 1)
	runner := w.startRunner(false)
	w.until("テーマのレーンが答え待ちになる", flowLimit, func() bool { return w.laneState(flowThemeLane) == "awaiting_answer" })
	w.crashRunner(runner)
	w.sys.answer(w, flowThemeLane, result.Answer{Question: "question-1", Choice: "keep", Text: flowAnswerText})
	runner = w.startRunner(false)
	w.crashRunner(runner)
	runner = w.startRunner(false)
	w.until("周が終わる", flowLimit, flowFinished(w))
	w.onePullRequest()
	briefs := w.briefs(domain.StepDesign)
	if len(briefs) < 2 {
		t.Fatalf("答えた後に design を起こしていない（%d 回）", len(briefs))
	}
	for _, b := range briefs[1:] {
		if !strings.Contains(b, flowAnswerText) {
			t.Fatal("答えた後の design の依頼文に答えが無い")
		}
	}
	if n := w.count(domain.InstructionKind, func(e domain.Entry) bool { return e.Instruction() == domain.Abandon }); n != 0 {
		t.Fatal("答えた後にテーマが打ち切られた")
	}
	if code := w.haltRunner(runner); code != 0 {
		t.Fatalf("止めたランナーの終了コード %d", code)
	}
}

func TestScenarioDeniedMidwayRetriesAnotherWay(t *testing.T) {
	t.Parallel()
	humanDeniedMidwayRetriesAnotherWay(t, worldNew(t))
}

//declscope:shared
func humanDeniedMidwayRetriesAnotherWay(t *testing.T, w *world) {
	w.rule(string(domain.StepDesign), script.DoDenied, 1)
	runner := w.startRunner(false)
	w.until("周が終わる", flowLimit, flowFinished(w))
	w.onePullRequest()
	w.noQuestion()
	briefs := w.briefs(domain.StepDesign)
	if len(briefs) != 2 {
		t.Fatalf("design を %d 回起こした（断られた1回とやり直しの1回のはず）", len(briefs))
	}
	if !strings.Contains(briefs[1], worldDenied) || !strings.Contains(briefs[1], "別の道") {
		t.Fatal("断られた後の design の依頼文に、断りの文と別の道の指示が無い")
	}
	denied := w.count(domain.RunEnded, func(e domain.Entry) bool { return e.Reason() == domain.PermissionDenied && e.Note() == worldDenied })
	if denied != 1 {
		t.Fatalf("断られた操作が記録に %d 行（1行のはず）", denied)
	}
	if code := w.haltRunner(runner); code != 0 {
		t.Fatalf("止めたランナーの終了コード %d", code)
	}
}

func TestScenarioSameDenialTwiceEscalatesOnlyTheTheme(t *testing.T) {
	t.Parallel()
	humanSameDenialTwiceEscalatesOnlyTheTheme(t, worldNew(t))
}

//declscope:shared
func humanSameDenialTwiceEscalatesOnlyTheTheme(t *testing.T, w *world) {
	w.rule(string(domain.StepDesign), script.DoDenied)
	runner := w.startRunner(false)
	w.until("テーマのレーンがエスカレーション済みになる", flowLimit, func() bool { return w.laneState(flowThemeLane) == "escalated" })
	if cause := w.escalation(flowThemeLane); cause != domain.RepeatedDenial {
		t.Fatalf("エスカレーションの訳が %q（repeated_denial のはず）", cause)
	}
	if n := len(w.briefs(domain.StepDesign)); n != 2 {
		t.Fatalf("design を %d 回起こした（2回のはず）", n)
	}
	if n := w.count(domain.EscalatedKind, func(e domain.Entry) bool { return e.Lane() == "" }); n != 0 {
		t.Fatal("テーマだけのはずが、ループ全体を人へ渡した")
	}
	if len(w.pullRequests()) != 0 {
		t.Fatal("断られ続けたテーマが PR を出した")
	}
	w.noQuestion()
	if code := w.haltRunner(runner); code != 0 {
		t.Fatalf("止めたランナーの終了コード %d", code)
	}
}

func TestScenarioPreflightDenialStartsNoAgent(t *testing.T) {
	t.Parallel()
	humanPreflightDenialStartsNoAgent(t, worldNew(t))
}

//declscope:shared
func humanPreflightDenialStartsNoAgent(t *testing.T, w *world) {
	w.script.GitHubAuth = "fail"
	w.saveScript()
	runner := w.startRunner(false)
	loopWide := func(e domain.Entry) bool { return e.Lane() == "" && e.Cause() == domain.PreflightDenied }
	w.until("事前点検で断られて1枚が出る", flowLimit, func() bool { return w.count(domain.EscalatedKind, loopWide) > 0 })
	w.crashRunner(runner)
	runner = w.startRunner(false)
	w.until("起こし直したランナーが起きる", flowLimit, func() bool { return w.count(domain.Booted, nil) == 2 })
	for _, e := range w.entries() {
		if loopWide(e) && (!strings.Contains(e.Note(), "GitHub の認証") || !strings.Contains(e.Note(), "トークンは使っていません")) {
			t.Fatalf("1枚の文に、断られた点検とトークンを使っていないことが無い: %q", e.Note())
		}
	}
	if n := w.count(domain.EscalatedKind, loopWide); n != 1 {
		t.Fatalf("ループ全体のエスカレーションが %d 枚（再開するまで1枚のはず）", n)
	}
	if n := len(w.starts()); n != 0 {
		t.Fatalf("事前点検で断られたのに、エージェントを %d 回起こした", n)
	}
	if n := w.count(domain.Issued, nil); n != 0 {
		t.Fatalf("事前点検で断られたのに、%d 回番号を出した", n)
	}
	if code := w.haltRunner(runner); code != 0 {
		t.Fatalf("止めたランナーの終了コード %d", code)
	}
	w.script.GitHubAuth = ""
	w.saveScript()
	runner = w.startRunner(true)
	w.until("直して再開した後に周が終わる", flowLimit, flowFinished(w))
	w.onePullRequest()
	w.noQuestion()
	if code := w.haltRunner(runner); code != 0 {
		t.Fatalf("止めたランナーの終了コード %d", code)
	}
}

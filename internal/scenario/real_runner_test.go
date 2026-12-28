//go:build unix

//declscope:namespace real

package scenario

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/scenario/script"
)

// WHY: --lease を渡さないと、固まる子が既定の時間の上限まで残り、筋書きが時間切れになる
type realRunnerSystem struct {
	realSystem
}

func (s realRunnerSystem) runner(w *world, resume bool) *exec.Cmd {
	cmd := s.realSystem.runner(w, resume)
	if w.leaseMS > 0 {
		cmd.Args = append(cmd.Args, "--lease", fmt.Sprintf("%dms", w.leaseMS))
	}
	return cmd
}

func realRunnerWorld(t *testing.T, more ...string) *world {
	t.Helper()
	w := realWorld(t, more...)
	sys, ok := w.sys.(realSystem)
	if !ok {
		t.Fatal("本物の系でない")
	}
	w.sys, w.branch = realRunnerSystem{realSystem: sys}, wrap.ThemeBranch(shape.Order{Round: 1, Theme: worldTheme, Branch: worldTheme})
	return w
}

func TestScenarioRealCrashesAnywhereStillReachPR(t *testing.T) {
	t.Parallel()
	crashAnywhereStillReachPR(t, realRunnerWorld(t))
}

func TestScenarioRealRunnerCrashLeavesOneWriterPerWorktree(t *testing.T) {
	t.Parallel()
	crashLeavesOneWriterPerWorktree(t, realRunnerWorld(t))
}

func TestScenarioRealAnswerSurvivesRunnerCrashes(t *testing.T) {
	t.Parallel()
	humanAnswerSurvivesRunnerCrashes(t, realRunnerWorld(t))
}

func TestScenarioRealDeniedMidwayRetriesAnotherWay(t *testing.T) {
	t.Parallel()
	humanDeniedMidwayRetriesAnotherWay(t, realRunnerWorld(t))
}

func TestScenarioRealSameDenialTwiceEscalatesOnlyTheTheme(t *testing.T) {
	t.Parallel()
	humanSameDenialTwiceEscalatesOnlyTheTheme(t, realRunnerWorld(t))
}

func TestScenarioRealPreflightDenialStartsNoAgent(t *testing.T) {
	t.Parallel()
	humanPreflightDenialStartsNoAgent(t, realRunnerWorld(t))
}

func TestScenarioRealCrashingForeverEscalatesWithinTheLimit(t *testing.T) {
	t.Parallel()
	w := realRunnerWorld(t)
	w.rule(string(domain.StepDesign), script.DoCrash)
	runner := w.startRunner(false)
	w.until("テーマのレーンがエスカレーション済みになる", realLimit, func() bool { return w.laneState(flowThemeLane) == "escalated" })
	if cause := w.escalation(flowThemeLane); cause != domain.LimitReached {
		t.Fatalf("エスカレーションの訳が %q（limit_reached のはず）", cause)
	}
	if n := len(w.briefs(domain.StepDesign)); n != 3 {
		t.Fatalf("design を %d 回起こした（試行の上限の3回のはず）", n)
	}
	if len(w.pullRequests()) != 0 {
		t.Fatal("落ち続けたテーマが PR を出した")
	}
	if code := w.haltRunner(runner); code != 0 {
		t.Fatalf("止めたランナーの終了コード %d", code)
	}
}

func TestScenarioRealPublishCrashLeavesOnePR(t *testing.T) {
	t.Parallel()
	outlet := filepath.Join(t.TempDir(), "publish.sh")
	if err := os.WriteFile(outlet, []byte("exec '"+mainFakes["fakegithub"]+"' \"$@\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, at := range []string{"push", "pr"} {
		at := at
		t.Run(at, func(t *testing.T) {
			t.Parallel()
			w := realRunnerWorld(t, "publish-command: "+outlet)
			w.script.Publish = []script.PublishRule{{On: []int{1}, At: at}}
			w.saveScript()
			runner := w.startRunner(false)
			w.until("周が終わる", realLimit, flowFinished(w))
			w.onePullRequest()
			if n := w.lines(script.KillsFile); n != 1 {
				t.Fatalf("出し口が包みを落とした回数が %d（1回のはず）", n)
			}
			crashSameRestart(t, w, domain.StepPublish)
			if code := w.haltRunner(runner); code != 0 {
				t.Fatalf("止めたランナーの終了コード %d", code)
			}
		})
	}
}

func TestScenarioRealBrokenRecordLineIsSetAside(t *testing.T) {
	t.Parallel()
	crashBrokenRecordLineIsSetAside(t, realRunnerWorld(t))
}

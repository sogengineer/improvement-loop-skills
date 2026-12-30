//declscope:core

package stepcli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/engine"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/check"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/settings"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/templates"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func TestWithoutATableTheStepChecksWithTheCheckCommand(t *testing.T) {
	c := checksOf("/no/such/loopctl", t.TempDir(), settings.Settings{CheckCommand: "true"}, "main", nil, "")
	got, _, err := c.Plan(context.Background(), t.TempDir())
	if err != nil || len(got) != 1 || got[0] != check.CommandName {
		t.Fatalf("%v %v", got, err)
	}
	if named(false, check.BaselineName) != "" || named(true, check.BaselineName) != check.BaselineName {
		t.Fatal("設定に無い組の名")
	}
}

func TestTheTableIsComparedWithTheMainThatTheThemeTakesIn(t *testing.T) {
	project := t.TempDir()
	if err := os.Mkdir(filepath.Join(project, "tools"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, "tools", "check-plan.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	self := filepath.Join(t.TempDir(), "loopctl")
	body := "#!/bin/sh\ncase \"$*\" in\n\"dev checkplan plan --stage check --base origin/develop\") echo '| A1 | 回す | - |' ;;\n\"dev checkplan run --stage check --base origin/develop\") ;;\n*) echo \"$*\" >&2; exit 1 ;;\nesac\n"
	if err := os.WriteFile(self, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	c := checksOf(self, project, settings.Settings{}, "origin/develop", os.Environ(), "")
	ids, _, err := c.Plan(context.Background(), project)
	if err != nil || len(ids) != 1 || ids[0] != "A1" {
		t.Fatalf("選ぶとき: %v %v", ids, err)
	}
	if passed, _, err := c.Run(context.Background(), project, ids[0]); err != nil || !passed {
		t.Fatalf("回すとき: %v %v", passed, err)
	}
}

func TestTheIntakeBriefCarriesTheImpactAxesFromTheConfig(t *testing.T) {
	project, err := settings.ReadProject("../../../../skills/improvement-loop/references/config.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	text, err := engine.NewBriefs(templates.New(), "/r").WithProject(project).Render(domain.StepIntake,
		wrap.BriefInputs{Order: shape.Order{Round: 1, Lane: "r1", Step: domain.StepIntake, Attempt: 1}})
	if err != nil || !strings.Contains(text, "| 軸 | 問い |") || !strings.Contains(text, "| 事業 |") {
		t.Fatalf("%v\n%s", err, text)
	}
}

func TestProductionDepsCarryTheProjectSettingsAndTheCheckCommand(t *testing.T) {
	loop, project := t.TempDir(), t.TempDir()
	text := "reports-dir: /r\nproject-dir: " + project + "\ncheck-command: 'true'\nimpact-axes:\n  - 軸: 継続\n    問い: 続くか\n"
	if err := os.WriteFile(settings.Pinned(loop), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	d, err := productionDeps(shape.Order{Loop: loop, Project: project})
	if err != nil {
		t.Fatal(err)
	}
	brief, err := d.RenderBrief(domain.StepIntake, wrap.BriefInputs{Order: shape.Order{Round: 1, Lane: "r1", Step: domain.StepIntake, Attempt: 1}})
	if err != nil || !strings.Contains(brief, "| 継続 | 続くか |") {
		t.Fatalf("%v\n%s", err, brief)
	}
	if got, _, err := d.Checks.Plan(context.Background(), project); err != nil || len(got) != 1 || got[0] != check.CommandName {
		t.Fatalf("%v %v", got, err)
	}
	if d.Baseline != check.BaselineName || d.PrePublish != "" {
		t.Fatalf("基本の検証 %q・PR の前の検査 %q", d.Baseline, d.PrePublish)
	}
	path := filepath.Join(loop, "r.result.json")
	if err := d.Outcomes.Write(path, shape.Outcome{Reply: "断られた返答"}); err != nil {
		t.Fatal(err)
	}
	if got, _, err := d.ReadOutcome(path); err != nil || got.Reply != "断られた返答" {
		t.Fatalf("前の試行の返答を読めない: %+v %v", got, err)
	}
}

func TestTheDesignBriefNamesThePrePullCheckAndThePublishCommandOfTheConfig(t *testing.T) {
	loop, project := t.TempDir(), t.TempDir()
	text := "reports-dir: /r\nproject-dir: " + project + "\npre-pr-check-command: make pr\npublish-command: /s/publish.sh\n"
	if err := os.WriteFile(settings.Pinned(loop), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	d, err := productionDeps(shape.Order{Loop: loop, Project: project})
	if err != nil {
		t.Fatal(err)
	}
	brief, err := d.RenderBrief(domain.StepDesign, wrap.BriefInputs{Order: shape.Order{Round: 1, Theme: "t", Lane: "r1/t", Step: domain.StepDesign, Attempt: 1}})
	if err != nil || !strings.Contains(brief, "- PR の前の検査: make pr\n") || !strings.Contains(brief, "- PR の出し口（スクリプト）: /s/publish.sh\n") {
		t.Fatalf("%v\n%s", err, brief)
	}
}

func TestSeatCommandsFollowTheCompatibleNamesAndByRole(t *testing.T) {
	s := settings.Settings{Agent: "wrap -p", Review: "codex exec", FallbackAgent: "wrap --model fable", Compatible: []string{"wrap"}}
	if got := strings.Join(agentArgv(s, engine.SeatMain), " "); got != "wrap -p --output-format stream-json --verbose" {
		t.Fatalf("既定の席 %q", got)
	}
	if got := strings.Join(agentArgv(s, engine.SeatIndependent), " "); got != "codex exec" {
		t.Fatalf("独立レビュー %q", got)
	}
	if got := strings.Join(agentArgv(s, engine.SeatFallback), " "); got != "wrap --model fable --output-format stream-json --verbose" {
		t.Fatalf("代わりの席 %q", got)
	}
	s.Compatible = nil
	if got := strings.Join(agentArgv(s, engine.SeatMain), " "); got != "wrap -p" {
		t.Fatalf("互換と書いていないのに経過の出力を足した %q", got)
	}
	s.FallbackAgent = ""
	if got := strings.Join(agentArgv(s, engine.SeatFallback), " "); got != "wrap -p" {
		t.Fatalf("by-role が無いときの代わりの席 %q", got)
	}
}

func TestEveryAgentSeatIsMarkedAsAStepAgent(t *testing.T) {
	dir := t.TempDir()
	body := []byte("#!/bin/sh\ncat >/dev/null\necho \"$LOOP_STEP_AGENT\"\n")
	for _, name := range []string{"claude", "codex"} {
		if err := os.WriteFile(filepath.Join(dir, name), body, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	s := settings.Settings{Agent: filepath.Join(dir, "claude"), Review: filepath.Join(dir, "codex"), FallbackAgent: filepath.Join(dir, "claude") + " --model fable"}
	env := append(os.Environ(), "LOOP_STEP_AGENT=0")
	for _, seat := range []string{engine.SeatMain, engine.SeatIndependent, engine.SeatFallback} {
		reply, _, err := agentOf(s, seat, env).Run(context.Background(), "fable", seat, t.TempDir(), "")
		if err != nil || reply != "1" {
			t.Errorf("席 %q: %q %v", seat, reply, err)
		}
	}
}

func TestTheCheckAndThePublishCommandAreNotMarkedAsAStepAgent(t *testing.T) {
	t.Setenv("LOOP_STEP_AGENT", "")
	if err := os.Unsetenv("LOOP_STEP_AGENT"); err != nil {
		t.Fatal(err)
	}
	loop, project := t.TempDir(), t.TempDir()
	script := filepath.Join(loop, "publish.sh")
	// WHY: 終了コード3で終わると公開の後の gh の問い合わせに進まず、本物の gh を呼ばない
	if err := os.WriteFile(script, []byte("echo \"mark=${LOOP_STEP_AGENT-unset}\" >&2\nexit 3\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	text := "reports-dir: /r\nproject-dir: " + project + "\ncheck-command: test \"${LOOP_STEP_AGENT-unset}\" = unset\npublish-command: " + script + "\n"
	if err := os.WriteFile(settings.Pinned(loop), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	d, err := productionDeps(shape.Order{Loop: loop, Project: project, Cwd: project})
	if err != nil {
		t.Fatal(err)
	}
	if passed, _, err := d.Checks.Run(context.Background(), project, check.CommandName); err != nil || !passed {
		t.Errorf("検査の環境に LOOP_STEP_AGENT が入った: %v %v", passed, err)
	}
	var refused *wrap.RefusedError
	if _, err := d.Publisher.Publish(context.Background(), "b", "t", "body", false); !errors.As(err, &refused) || refused.Text != "mark=unset" {
		t.Errorf("公開の環境に LOOP_STEP_AGENT が入った: %v", err)
	}
}

func TestAFailedCheckKeepsItsOutputNextToTheResultOfItsStep(t *testing.T) {
	loop, project := t.TempDir(), t.TempDir()
	text := "reports-dir: /r\nproject-dir: " + project + "\ncheck-command: echo 原因; exit 1\n"
	if err := os.WriteFile(settings.Pinned(loop), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	const lane = "r1/t"
	d, err := productionDeps(shape.Order{Loop: loop, Project: project, Cwd: project, Lane: lane, Token: 7, ResultPath: wrap.StepFile(loop, lane, 7, wrap.ResultSuffix)})
	if err != nil {
		t.Fatal(err)
	}
	if passed, _, err := d.Checks.Run(context.Background(), project, check.CommandName); passed || err == nil {
		t.Fatalf("落ちるはずの検査 %v %v", passed, err)
	}
	if kept, err := os.ReadFile(wrap.StepFile(loop, lane, 7, ".check.log")); err != nil || !strings.Contains(string(kept), "原因\n") {
		t.Errorf("落ちた検査の出力 %q %v", kept, err)
	}
}

// WHY: main のブランチなら push の前に断られ、本物の gh を呼ばない
func TestWithoutAPublishCommandTheBundledScriptPublishes(t *testing.T) {
	loop, project := t.TempDir(), t.TempDir()
	git(t, os.Environ(), project, "init", "-q", "-b", "main")
	for _, written := range []string{"", "publish-command: null\n"} {
		text := "reports-dir: /r\nproject-dir: " + project + "\n" + written
		if err := os.WriteFile(settings.Pinned(loop), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		d, err := productionDeps(shape.Order{Loop: loop, Project: project, Cwd: project})
		if err != nil {
			t.Fatal(err)
		}
		var refused *wrap.RefusedError
		if _, err := d.Publisher.Publish(context.Background(), "main", "t", "body", false); !errors.As(err, &refused) || !strings.Contains(refused.Text, "feature/ で始まるブランチでない") {
			t.Errorf("設定 %q で付属のスクリプトが動かない: %v", written, err)
		}
	}
}

func TestAPlainReviewCommandIsStartedWithoutTheRoleModel(t *testing.T) {
	cmd := filepath.Join(t.TempDir(), "codex")
	if err := os.WriteFile(cmd, []byte("#!/bin/sh\necho \"$@\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	reply, _, err := agentOf(settings.Settings{Agent: "claude -p", Review: cmd + " exec"}, engine.SeatIndependent, os.Environ()).
		Run(context.Background(), "fable", engine.SeatIndependent, t.TempDir(), "")
	if err != nil || reply != "exec" {
		t.Fatalf("%q %v", reply, err)
	}
}

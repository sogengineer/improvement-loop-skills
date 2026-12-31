//declscope:core

package stepcli

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/engine"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/reply"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/step"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/agent"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/check"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/clock"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/formal"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/outcomefile"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/publish"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/settings"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/templates"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/worktree"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/recordfile"
)

// WHY: git が返らないとステップが始まらないので、読み取りの時間を区切る
const mainLimit = 10 * time.Second

const (
	figuresName = "r%d-figures.md"

	// WHY: ランナーが検査の空きのロックを置くフォルダと同じ名にする
	runnerFolder = "go-runner"

	outputFormatFlag = "--output-format"
	verboseFlag      = "--verbose"
)

// WHY: 人の今の設定を読むと途中の書き換えで動きが変わるので、ループを始めたときの写しを読む
func productionDeps(o shape.Order) (wrap.Deps, error) {
	self, err := os.Executable()
	if err != nil {
		return wrap.Deps{}, err
	}
	s, err := settings.Read(settings.Pinned(o.Loop))
	if err != nil {
		return wrap.Deps{}, err
	}
	project, err := settings.ReadProject(settings.Pinned(o.Loop))
	if err != nil {
		return wrap.Deps{}, err
	}
	project.Guarded, project.Work, project.Quota = s.GuardTest != "", step.IntakeWork(len(project.Market) > 0, !s.NoGrowth, settings.Inbox(s.Requests), s.ThemesPerRound), s.ThemesPerRound
	project.PrePublish, project.Publish, project.Rules = s.PrePRCheck, s.Publish, s.ImplementCheck
	if s.GuardTest != "" && s.GuardLint != "" {
		project.LintPaths = s.GuardPaths
	}
	env := os.Environ()
	mainRef := worktree.NewMainline(o.Project, s.MainBranch, mainLimit).Ref(context.Background())
	d := wrap.Deps{
		Worktree:    worktree.NewWorktree(o.Project, s.MainBranch, s.Language),
		Publisher:   publish.NewPublisher("gh", s.Publish, o.Cwd, s.MainBranch, publishEnv(env, s)),
		Checks:      checksOf(self, o.Project, s, mainRef, env, wrap.CheckOutput(o, o.Token), wholeOf(o, s)),
		Agent:       agentOf(s, o.Seat, env),
		Outcomes:    outcomefile.NewWriter(),
		CheckReply:  reply.CheckAt(engine.DesignDocument(o), engine.PullBodyDocument(o), s.Language, roomOptions(s)...),
		Document:    readText,
		RenderBrief: engine.NewBriefs(templates.New(), s.Requests).WithProject(project).WithLanguage(s.Language).Render,
		Entries:     recordfile.NewRecordReader(settings.Record(o.Loop)).Entries,
		ReadOutcome: outcomefile.NewReader().Read,
		Figures:     figures(o.Loop, s.Language),
		Declared:    engine.Declared,
		MainRef:     mainRef,
		PrePublish:  named(s.PrePRCheck != "", check.PrePublishName),
		Baseline:    named(s.BaselineCheck && s.CheckCommand != "", check.BaselineName),
		Prepare:     named(s.PrepareCommand != "", check.PrepareName),
		Rules:       named(s.ImplementCheck != "", check.WholeName),
		Defects:     engine.Defects,
		Guarded:     s.GuardTest != "",
		Now:         clock.Now,
		Wait:        clock.Wait,
		MinFree:     s.MinFree,
		Language:    s.Language,
	}
	if s.FormalCheck {
		document, body := engine.DesignDocument(o), engine.PullBodyDocument(o)
		d.Formal = formal.New(s.TakesModel(seatCommand(s, o.Seat)))
		d.CheckFormal, d.CheckSkipped = reply.CheckFormalAt(document, body, s.Language, roomOptions(s)...), reply.CheckFormalSkippedAt(document, body, s.Language, roomOptions(s)...)
	}
	if s.BudgetCommand != "" {
		d.Room = check.Room{Command: s.BudgetCommand, Env: env}
	}
	return d, nil
}

func roomOptions(s settings.Settings) []reply.ShapeGrowthOption {
	if s.BudgetCommand == "" {
		return nil
	}
	return []reply.ShapeGrowthOption{reply.ShapeGrowthAsked}
}

// WHY: 渡さないと公開のスクリプトが日本語で断り、後の値が勝つので人の環境の値も上書きする
func publishEnv(env []string, s settings.Settings) []string {
	return append(env[:len(env):len(env)], "PUBLISH_LANGUAGE="+string(s.Language))
}

// WHY: 表の無い対象で checkplan を呼ぶと、検査の結果が書けず「返答なし」を繰り返す
func checksOf(self, project string, s settings.Settings, mainRef string, env []string, output string, whole ...check.Whole) wrap.CheckPort {
	cmds := check.Commands{Check: s.CheckCommand, Build: s.BuildCommand, PrePublish: s.PrePRCheck, Baseline: s.BaselineCheck, Guard: s.GuardTest, Lint: s.GuardLint, LintPaths: s.GuardPaths, Project: project, MainRef: mainRef, Prepare: s.PrepareCommand, Output: output}
	for _, w := range whole {
		cmds.Whole = w
	}
	if !check.HasTable(project) {
		return check.NewChecks(nil, nil, env, clock.Now, cmds)
	}
	// WHY: 表の既定は手元の main で、マージの後も進まない。古い main と比べると、触っていない所の検査まで回る
	planner := func(verb string) []string {
		return []string{self, "dev", "checkplan", verb, "--stage", "check", "--base", mainRef}
	}
	return check.NewChecks(planner("plan"), planner("run"), env, clock.Now, cmds)
}

// WHY: リースの切れる1分前に止めないと、結果を書く前に試行ごと失う
func wholeOf(o shape.Order, s settings.Settings) check.Whole {
	w := check.Whole{Command: s.ImplementCheck, SlotDir: filepath.Join(o.Loop, runnerFolder), Slots: s.CheckSlots, Wait: clock.Wait}
	if o.LeaseUntil > 0 {
		w.Until = o.LeaseUntil.Add(-domain.Minute)
	}
	return w
}

func readText(path string) (string, error) {
	raw, err := os.ReadFile(path)
	return string(raw), err
}

func named(on bool, name string) string {
	if on {
		return name
	}
	return ""
}

// WHY: stream-json は --verbose が無いと落ちるので、出力の形だけ書いた文にも --verbose を足す
func agentArgv(s settings.Settings, seat string) []string {
	command := seatCommand(s, seat)
	argv := strings.Fields(command)
	if !s.TakesModel(command) {
		return argv
	}
	if !agent.HasFlag(argv, outputFormatFlag) {
		argv = append(argv, outputFormatFlag, settings.StreamFormat)
	}
	if !agent.HasFlag(argv, verboseFlag) {
		argv = append(argv, verboseFlag)
	}
	return argv
}

func seatCommand(s settings.Settings, seat string) string {
	switch {
	case seat == engine.SeatIndependent:
		return s.Review
	case seat == engine.SeatFallback && s.FallbackAgent != "":
		return s.FallbackAgent
	}
	return s.Agent
}

// WHY: claude 互換でないコマンドは --model を受けないことがあるので、役割のモデルを足さない
func agentOf(s settings.Settings, seat string, env []string) wrap.AgentPort {
	argv := agentArgv(s, seat)
	// WHY: この環境変数が無いと、エージェントの PR のマージと draft の解除をフックが断れない
	env = append(env[:len(env):len(env)], "LOOP_STEP_AGENT=1")
	if s.TakesModel(seatCommand(s, seat)) {
		return agent.NewAgent(argv, env)
	}
	return agent.NewPlainAgent(argv, env)
}

func figures(loop string, l message.Language) func(int, []domain.Entry) (string, error) {
	return func(round int, entries []domain.Entry) (string, error) {
		path := filepath.Join(loop, fmt.Sprintf(figuresName, round))
		if err := os.WriteFile(path, []byte(engine.FiguresTableIn(entries, round, nil, l)), 0o600); err != nil {
			return "", err
		}
		return path, nil
	}
}

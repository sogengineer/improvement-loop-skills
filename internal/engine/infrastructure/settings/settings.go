//declscope:core

package settings

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/goccy/go-yaml"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

const (
	loopFolder   = "harness"
	pinnedName   = "config.yaml"
	recordName   = "go-runner.jsonl"
	defaultAgent = "claude -p"
	defaultMain  = "main"
	defaultFall  = "fable"
	noFallback   = "none"
	formalOff    = "off"
	formalAuto   = "auto"
	fallbackRole = "second-opinion-fallback"
	defaultSlots = 1 // WHY: 2以上にすると、公開どうしの git fetch が参照のロックでぶつかり、試行を失う
)

var ErrIncomplete = message.Errorf("設定に reports-dir と project-dir が要る", "The settings need reports-dir and project-dir")

type file struct {
	ReportsDir     string            `yaml:"reports-dir"`
	RequestsDir    string            `yaml:"requests-dir"`
	ProjectDir     string            `yaml:"project-dir"`
	WorktreesDir   string            `yaml:"worktrees-dir"`
	WorktreePrefix string            `yaml:"worktree-prefix"`
	MainBranch     string            `yaml:"main-branch"`
	Language       string            `yaml:"language"`
	Rounds         int               `yaml:"rounds"`
	ThemesPerRound int               `yaml:"themes-per-round"`
	SecondOpinion  string            `yaml:"second-opinion-command"`
	Fallback       *string           `yaml:"second-opinion-fallback"`
	PublishCommand *string           `yaml:"publish-command"`
	CheckCommand   string            `yaml:"check-command"`
	BuildCommand   string            `yaml:"build-command"`
	PrepareCommand string            `yaml:"prepare-command"`
	ImplementCheck string            `yaml:"implement-check-command"`
	BudgetCommand  string            `yaml:"budget-command"`
	PrePRCheck     *string           `yaml:"pre-pr-check-command"`
	Roles          map[string]string `yaml:"roles"`
	Harness        struct {
		BaselineCheck *bool    `yaml:"baseline-check"`
		CheckSlots    any      `yaml:"check-concurrency"`
		MinFree       any      `yaml:"min-free-space"`
		FormalCheck   any      `yaml:"formal-check"`
		Disable       []string `yaml:"disable"`
		GuardTest     string   `yaml:"guard-test-command"`
		GuardLint     string   `yaml:"guard-lint-command"`
		GuardPaths    []string `yaml:"guard-lint-paths"`
		Runner        struct {
			Command    string            `yaml:"command"`
			Compatible []string          `yaml:"claude-compatible"`
			ByRole     map[string]string `yaml:"by-role"`
		} `yaml:"runner"`
		Follow struct {
			FetchSeconds int `yaml:"fetch-seconds"`
			PullSeconds  int `yaml:"pull-seconds"`
		} `yaml:"follow"`
		Lease struct {
			CheckSeconds   int `yaml:"check-seconds"`
			PublishSeconds int `yaml:"publish-seconds"`
		} `yaml:"lease"`
		QuestionNotify struct {
			Command string `yaml:"command"`
		} `yaml:"question-notify"`
	} `yaml:"harness"`
}

// WHY: Publish は bash <値> で起こすので、コマンドと引数の並びを書くと起こせない
type Settings struct {
	Path, Digest, Loop, Requests, Project, Worktrees, Prefix, MainBranch string
	Rounds, ThemesPerRound, FetchSeconds, PullSeconds                    int
	Agent, Review, Fallback, Publish, FallbackAgent                      string
	Roles                                                                map[string]string
	CheckCommand, BuildCommand, PrePRCheck, PrepareCommand               string
	ImplementCheck, BudgetCommand                                        string
	BaselineCheck, NoGrowth, FormalCheck                                 bool
	Compatible                                                           []string
	CheckLeaseSeconds, PublishLeaseSeconds, CheckSlots                   int
	GuardTest, GuardLint                                                 string
	GuardPaths                                                           []string
	Notice                                                               string
	MinFree                                                              int64
	Language                                                             message.Language
}

func Read(path string) (Settings, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Settings{}, message.Errorf("設定を読めない: %w", "Cannot read the settings: %w", err)
	}
	var f file
	f.Harness.CheckSlots = uint64(defaultSlots)
	if err := yaml.Unmarshal(raw, &f); err != nil {
		return Settings{}, message.Errorf("設定を YAML として読めない（%s）: %w", "Cannot read the settings as YAML (%s): %w", path, err)
	}
	if f.ReportsDir == "" || f.ProjectDir == "" {
		return Settings{}, ErrIncomplete
	}
	sum := sha256.Sum256(raw)
	s := Settings{Path: path, Digest: hex.EncodeToString(sum[:]), Loop: filepath.Join(f.ReportsDir, loopFolder), Requests: f.RequestsDir,
		Project: f.ProjectDir, Worktrees: f.WorktreesDir, Prefix: f.WorktreePrefix, MainBranch: orDefault(f.MainBranch, defaultMain),
		Rounds: f.Rounds, ThemesPerRound: f.ThemesPerRound,
		Agent: orDefault(f.Harness.Runner.Command, defaultAgent), Review: f.SecondOpinion, Fallback: defaultFall, Roles: f.Roles,
		FetchSeconds: f.Harness.Follow.FetchSeconds, PullSeconds: f.Harness.Follow.PullSeconds,
		CheckCommand: strings.TrimSpace(f.CheckCommand), BuildCommand: strings.TrimSpace(f.BuildCommand), PrepareCommand: strings.TrimSpace(f.PrepareCommand), BaselineCheck: f.Harness.BaselineCheck == nil || *f.Harness.BaselineCheck}
	s.ImplementCheck, s.BudgetCommand = strings.TrimSpace(f.ImplementCheck), strings.TrimSpace(f.BudgetCommand)
	s.Compatible, s.FallbackAgent = f.Harness.Runner.Compatible, strings.TrimSpace(f.Harness.Runner.ByRole[fallbackRole])
	s.CheckLeaseSeconds, s.PublishLeaseSeconds = f.Harness.Lease.CheckSeconds, f.Harness.Lease.PublishSeconds
	s.GuardTest, s.GuardLint, s.GuardPaths, s.Notice = strings.TrimSpace(f.Harness.GuardTest), strings.TrimSpace(f.Harness.GuardLint), f.Harness.GuardPaths, strings.TrimSpace(f.Harness.QuestionNotify.Command)
	if i := slices.IndexFunc(f.Harness.Disable, func(name string) bool { return name != "growth" }); i >= 0 {
		return Settings{}, message.Errorf("harness.disable に書けるのは growth だけ（%q は外せない。市場の調べは market-topics を空にして外す）",
			"harness.disable accepts only growth (%q cannot be turned off; to drop market research, leave market-topics empty)", f.Harness.Disable[i])
	}
	s.NoGrowth = len(f.Harness.Disable) > 0
	if s.FormalCheck, err = formalCheckOf(f.Harness.FormalCheck); err != nil {
		return Settings{}, err
	}
	slots, ok := f.Harness.CheckSlots.(uint64)
	if s.CheckSlots = int(slots); !ok || s.CheckSlots < 1 {
		return Settings{}, message.Errorf("harness.check-concurrency は1以上の整数にする（%v は使えない。書かなければ %d）",
			"harness.check-concurrency must be an integer of 1 or more (%v cannot be used; default: %d)", f.Harness.CheckSlots, defaultSlots)
	}
	if s.MinFree, err = sizeOf(f.Harness.MinFree); err != nil {
		return Settings{}, err
	}
	// WHY: 欄の無い前の版の設定を機械の言語で読むと、続いているループの文の言語が途中で変わる
	if s.Language, ok = message.NewLanguage(orDefault(f.Language, string(message.Japanese))); !ok {
		return Settings{}, message.Errorf("language は ja か en にする（%q は使えない。書かなければ ja）", "language must be ja or en (%q cannot be used; default: ja)", f.Language)
	}
	if f.PrePRCheck != nil {
		s.PrePRCheck = strings.TrimSpace(*f.PrePRCheck)
	}
	if s.Requests == "" {
		s.Requests = filepath.Join(f.ReportsDir, "requests")
	}
	if s.Worktrees == "" {
		s.Worktrees = filepath.Dir(f.ProjectDir)
	}
	if s.Review == "" {
		s.Review = s.Agent
	}
	switch {
	case f.Fallback != nil:
		s.Fallback = strings.TrimSpace(*f.Fallback)
		if strings.EqualFold(s.Fallback, noFallback) {
			s.Fallback = ""
		}
	case keyWritten(raw, fallbackRole):
		s.Fallback = ""
	}
	for _, command := range []string{s.Agent, s.Review} {
		if format, written := OutputFormat(command); IsClaude(command) && written && format != StreamFormat {
			return Settings{}, message.Errorf("claude 互換の起動の文（%s）の --output-format が %q。使用量を stream-json で読むので、--output-format を消すか stream-json にする",
				"The claude-compatible launch command (%s) has --output-format %q. Usage is read from stream-json, so remove --output-format or set it to stream-json", command, format)
		}
	}
	if reviewer, seat := Program(s.Review), Program(s.Agent); reviewer == "" || seat == "" || reviewer == seat {
		s.Fallback = ""
	}
	if f.PublishCommand != nil {
		s.Publish = strings.TrimSpace(*f.PublishCommand)
	}
	return s, nil
}

// WHY: 書き間違いを off と読むと、調べているつもりのループが1度も調べない
func formalCheckOf(written any) (bool, error) {
	switch written {
	case nil, "", formalOff:
		return false, nil
	case formalAuto:
		return true, nil
	}
	return false, message.Errorf("harness.formal-check は auto か off にする（%v は使えない。書かなければ off）",
		"harness.formal-check must be auto or off (%v cannot be used; default: off)", written)
}

// WHY: 受け箱の場所を Glob の型に読ませると、[ などを含む場所の要求を数え落とす
func Inbox(dir string) int {
	files, _ := fs.Glob(os.DirFS(dir), "[^.]*") // WHY: 無い受け箱は空と読む（人の要求は無いものとして進める）
	return len(files)
}

func Pinned(loop string) string {
	return filepath.Join(loop, pinnedName)
}

// WHY: 名前を変えると、今あるループの記録を読めなくなる
func Record(loop string) string {
	return filepath.Join(loop, recordName)
}

// WHY: *string で読むと、書かないと null が同じ nil になり、null の代えない指定が効かない
func keyWritten(raw []byte, key string) bool {
	var all map[string]any
	if yaml.Unmarshal(raw, &all) != nil {
		return false
	}
	_, ok := all[key]
	return ok
}

func orDefault(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

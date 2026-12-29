//declscope:core

package application

import (
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/distribution/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

const (
	newAgent    = "claude -p --permission-mode auto"
	newReviewer = "codex exec --sandbox read-only"
	newRounds   = 3
	newThemes   = 2
)

var (
	ErrNotRepository = message.Errorf("git のリポジトリでない。対象のリポジトリのフォルダで loopctl init を流す",
		"This is not a git repository. Run loopctl init in the folder of the target repository.")
	ErrNotGitHub = message.Errorf("origin が GitHub のリポジトリでない。origin に GitHub の URL を置いてから、もう一度 loopctl init を流す",
		"origin is not a GitHub repository. Point origin at its GitHub URL, then run loopctl init again.")
	ErrNoGh = message.Errorf("gh が無い。GitHub CLI を入れて gh auth login をしてから、もう一度 loopctl init を流す",
		"gh was not found. Install the GitHub CLI, run gh auth login, then run loopctl init again.")
	ErrNoPermission = message.Errorf("書き込む権限が無い", "You have no write access")
	ErrNoCommit     = message.Errorf("GitHub のリポジトリに、まだコミットが無い。最初のコミットを push してから、もう一度 loopctl init を流す",
		"The GitHub repository has no commits yet. Push the first commit, then run loopctl init again.")
	ErrNoClaude = message.Errorf("claude が無い。Claude Code を入れてから、もう一度 loopctl init を流す",
		"claude was not found. Install Claude Code, then run loopctl init again.")
	ErrOtherRepository = message.Errorf("別のリポジトリ", "another repository")
	ErrRunnerRunning   = message.Errorf("前のループのランナーが動いている", "The runner of the previous loop is still running")
)

type Repository interface {
	Root() (string, bool)
	Origin(root string) string
	Installed(program string) bool
	Hosted(origin string) (Hosted, error)
	Owns(root, project string) bool
	Facts(root string) domain.Facts
	CheckTable(root string) bool
	ReviewerReady() bool
	Drift(root, main string) (branch string, behind int)
	Remembered() string
	Remember(root, config string) error
}

type LoopFolder interface {
	Previous(config string) (previous Previous, found bool, err error)
	Place(repo string) (reports, config string, err error)
	Draft(plan Plan) (Draft, error)
	Write(draft Draft) error
	Register(config string) error
}

type Finisher interface {
	Needed(l message.Language) (bool, error)
	Finish(l message.Language) error
}

type Hosted struct {
	Repo, Branch, Summary, Permission string
}

type Previous struct {
	Config, Reports, Repo, Project, MainBranch string
	Prepare, Check, Build, Review, Agent       string
	Rounds, Themes                             int
	Started, Finished, Running                 bool
	Language                                   message.Language
	Text                                       string
}

type Plan struct {
	Repo, Project, MainBranch, Summary string
	Review, Agent, Reports, Config     string
	Prepare, Check, Build              domain.Command
	Rounds, Themes                     int
	Previous                           *Previous
	Missing                            string
	Finishing, Table                   bool
	Warnings                           []message.Text
	Language                           message.Language
}

type Draft struct {
	Config, Reports, Text string
	Rules                 map[string]string
	Rewrites              *Previous
}

type Initializer struct {
	repo     Repository
	folder   LoopFolder
	finisher Finisher
	machine  message.Language
}

func NewInitializer(repo Repository, folder LoopFolder, finisher Finisher, machine message.Language) Initializer {
	return Initializer{repo: repo, folder: folder, finisher: finisher, machine: machine}
}

// WHY: 断るときも言語を返さないと、呼ぶ側が、続けているループと違う言語で理由を出す
func (in Initializer) Survey(from string, asked message.Language) (Plan, error) {
	p := Plan{Agent: newAgent, Rounds: newRounds, Themes: newThemes, Language: in.machine}
	if asked != "" {
		p.Language = asked
	}
	root, ok := in.repo.Root()
	if !ok {
		return p, ErrNotRepository
	}
	hosted, err := in.hosted(root)
	if err != nil {
		return p, err
	}
	if !in.repo.Installed("claude") {
		return p, ErrNoClaude
	}
	p.Repo, p.Project, p.MainBranch, p.Summary = hosted.Repo, root, hosted.Branch, hosted.Summary
	if err := in.inherit(&p, from, asked); err != nil {
		return p, err
	}
	if p.Finishing, err = in.finisher.Needed(p.Language); err != nil {
		return p, err
	}
	p.Table = in.repo.CheckTable(p.Project)
	if p.Previous == nil {
		found := in.repo.Facts(root).Candidates()
		p.Prepare, p.Check, p.Build = found.Prepare(), found.Check(), found.Build()
		if in.repo.ReviewerReady() {
			p.Review = newReviewer
		}
	}
	p.Warnings = in.warnings(p)
	return p, nil
}

func (in Initializer) hosted(root string) (Hosted, error) {
	origin := in.repo.Origin(root)
	if origin == "" {
		return Hosted{}, ErrNotGitHub
	}
	if !in.repo.Installed("gh") {
		return Hosted{}, ErrNoGh
	}
	h, err := in.repo.Hosted(origin)
	if err != nil {
		return Hosted{}, message.Errorf("GitHub のリポジトリを読めない。gh auth login を確かめてから、もう一度 loopctl init を流す: %w",
			"Cannot read the GitHub repository. Check gh auth login, then run loopctl init again: %w", err)
	}
	switch {
	case h.Permission != "ADMIN" && h.Permission != "MAINTAIN" && h.Permission != "WRITE":
		return Hosted{}, message.Errorf("%s に%w。権限をもらってから、もう一度 loopctl init を流す",
			"%[2]w to %[1]s. Get access, then run loopctl init again.", h.Repo, ErrNoPermission)
	case h.Branch == "":
		return Hosted{}, ErrNoCommit
	}
	return h, nil
}

func (in Initializer) inherit(p *Plan, from string, asked message.Language) error {
	if from == "" {
		from = in.repo.Remembered()
	}
	var prev Previous
	found := false
	if from != "" {
		var err error
		if prev, found, err = in.folder.Previous(from); err != nil {
			return err
		}
		if !found {
			p.Missing = from
		}
	}
	if !found {
		var err error
		p.Reports, p.Config, err = in.folder.Place(p.Repo)
		return err
	}
	if !strings.EqualFold(prev.Repo, p.Repo) {
		return message.Errorf("前の設定 %s は%w（%s）の物。--from で今のリポジトリの設定を指して、もう一度 loopctl init を流す",
			"The previous settings %s belong to %w (%s). Point --from at the settings of this repository, then run loopctl init again.",
			prev.Config, ErrOtherRepository, prev.Repo)
	}
	if asked == "" {
		p.Language = prev.Language
	}
	if prev.Running {
		return message.Errorf("%w。loopctl runner instruct --config %s halt で止めてから、もう一度 loopctl init を流す",
			"%w. Stop it with loopctl runner instruct --config %s halt, then run loopctl init again.", ErrRunnerRunning, prev.Config)
	}
	p.Previous, p.MainBranch = &prev, prev.MainBranch
	// WHY: 別の clone や動かす前の場所を引き継ぐと、今いる所でないチェックアウトを読み書きする
	if in.repo.Owns(p.Project, prev.Project) {
		p.Project = prev.Project
	}
	p.Prepare, p.Check, p.Build = domain.NewCommand(prev.Prepare, ""), domain.NewCommand(prev.Check, ""), domain.NewCommand(prev.Build, "")
	p.Review, p.Agent, p.Rounds, p.Themes = prev.Review, prev.Agent, prev.Rounds, prev.Themes
	if !prev.Started && p.Project == prev.Project {
		p.Reports, p.Config = prev.Reports, prev.Config
		return nil
	}
	var err error
	p.Reports, p.Config, err = in.folder.Place(p.Repo)
	return err
}

func (in Initializer) warnings(p Plan) []message.Text {
	var out []message.Text
	branch, behind := in.repo.Drift(p.Project, p.MainBranch)
	if branch != p.MainBranch {
		out = append(out, message.New("本体のチェックアウトが %s を開いている（AI はここの中身を読んで困りごとを探す）。%s に切り替えてから回すとよい",
			"The main checkout is on %s. The AI reads these files to look for problems, so switch to %s before you run the loop.", branch, p.MainBranch))
	}
	if behind > 0 {
		out = append(out, message.New("手元の %s が origin/%s より %d コミット遅れている。git pull で合わせる",
			"Your local %s is behind origin/%s (missing commits: %d). Run git pull to catch up.", p.MainBranch, p.MainBranch, behind))
	}
	if p.Previous != nil && p.Previous.Started && !p.Previous.Finished {
		out = append(out, message.New("前のループがまだ途中（前のループは残る。これからの loopctl runner は新しい方を回す）",
			"The previous loop has not finished. It is kept, and loopctl runner runs the new one from now on."))
	}
	return out
}

// WHY: 設定の検めと仕上げを書くより先に済ませないと、途中で断ったときに作りかけが残る
func (in Initializer) Create(p Plan) (unregistered, err error) {
	draft, err := in.folder.Draft(p)
	if err != nil {
		return nil, err
	}
	if p.Finishing {
		if err := in.finisher.Finish(p.Language); err != nil {
			return nil, err
		}
	}
	if err := in.folder.Write(draft); err != nil {
		return nil, err
	}
	if err := in.repo.Remember(p.Project, draft.Config); err != nil {
		return nil, err
	}
	return in.folder.Register(draft.Config), nil
}

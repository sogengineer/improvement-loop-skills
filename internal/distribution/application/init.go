//declscope:core

package application

import (
	"errors"
	"fmt"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/distribution/domain"
)

const (
	newAgent    = "claude -p --permission-mode auto"
	newReviewer = "codex exec --sandbox read-only"
	newRounds   = 3
	newThemes   = 2
)

var (
	ErrNotRepository   = errors.New("git のリポジトリでない。対象のリポジトリのフォルダで loopctl init を流す")
	ErrNotGitHub       = errors.New("origin が GitHub のリポジトリでない。origin に GitHub の URL を置いてから、もう一度 loopctl init を流す")
	ErrNoGh            = errors.New("gh が無い。GitHub CLI を入れて gh auth login をしてから、もう一度 loopctl init を流す")
	ErrNoPermission    = errors.New("に書き込む権限が無い。権限をもらってから、もう一度 loopctl init を流す")
	ErrNoCommit        = errors.New("GitHub のリポジトリに、まだコミットが無い。最初のコミットを push してから、もう一度 loopctl init を流す")
	ErrNoClaude        = errors.New("claude が無い。Claude Code を入れてから、もう一度 loopctl init を流す")
	ErrOtherRepository = errors.New("別のリポジトリ")
	ErrRunnerRunning   = errors.New("前のループのランナーが動いている")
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
	Needed() (bool, error)
	Finish() error
}

type Hosted struct {
	Repo, Branch, Summary, Permission string
}

type Previous struct {
	Config, Reports, Repo, Project, MainBranch string
	Prepare, Check, Build, Review, Agent       string
	Rounds, Themes                             int
	Started, Finished, Running                 bool
}

type Plan struct {
	Repo, Project, MainBranch, Summary string
	Review, Agent, Reports, Config     string
	Prepare, Check, Build              domain.Command
	Rounds, Themes                     int
	Previous                           *Previous
	Missing                            string
	Finishing, Table                   bool
	Warnings                           []string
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
}

func NewInitializer(repo Repository, folder LoopFolder, finisher Finisher) Initializer {
	return Initializer{repo: repo, folder: folder, finisher: finisher}
}

func (in Initializer) Survey(from string) (Plan, error) {
	root, ok := in.repo.Root()
	if !ok {
		return Plan{}, ErrNotRepository
	}
	hosted, err := in.hosted(root)
	if err != nil {
		return Plan{}, err
	}
	if !in.repo.Installed("claude") {
		return Plan{}, ErrNoClaude
	}
	p := Plan{Repo: hosted.Repo, Project: root, MainBranch: hosted.Branch, Summary: hosted.Summary,
		Agent: newAgent, Rounds: newRounds, Themes: newThemes}
	if err := in.inherit(&p, from); err != nil {
		return Plan{}, err
	}
	if p.Finishing, err = in.finisher.Needed(); err != nil {
		return Plan{}, err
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
		return Hosted{}, fmt.Errorf("GitHub のリポジトリを読めない。gh auth login を確かめてから、もう一度 loopctl init を流す: %w", err)
	}
	switch {
	case h.Permission != "ADMIN" && h.Permission != "MAINTAIN" && h.Permission != "WRITE":
		return Hosted{}, fmt.Errorf("%s %w", h.Repo, ErrNoPermission)
	case h.Branch == "":
		return Hosted{}, ErrNoCommit
	}
	return h, nil
}

func (in Initializer) inherit(p *Plan, from string) error {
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
	switch {
	case !strings.EqualFold(prev.Repo, p.Repo):
		return fmt.Errorf("前の設定 %s は%w（%s）の物。--from で今のリポジトリの設定を指して、もう一度 loopctl init を流す", prev.Config, ErrOtherRepository, prev.Repo)
	case prev.Running:
		return fmt.Errorf("%w。loopctl runner instruct --config %s halt で止めてから、もう一度 loopctl init を流す", ErrRunnerRunning, prev.Config)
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

func (in Initializer) warnings(p Plan) []string {
	var out []string
	branch, behind := in.repo.Drift(p.Project, p.MainBranch)
	if branch != p.MainBranch {
		out = append(out, fmt.Sprintf("本体のチェックアウトが %s を開いている（AI はここの中身を読んで困りごとを探す）。%s に切り替えてから回すとよい", branch, p.MainBranch))
	}
	if behind > 0 {
		out = append(out, fmt.Sprintf("手元の %s が origin/%s より %d コミット遅れている。git pull で合わせる", p.MainBranch, p.MainBranch, behind))
	}
	if p.Previous != nil && p.Previous.Started && !p.Previous.Finished {
		out = append(out, "前のループがまだ途中（前のループは残る。これからの loopctl runner は新しい方を回す）")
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
		if err := in.finisher.Finish(); err != nil {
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

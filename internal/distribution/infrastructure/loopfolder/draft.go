//declscope:core

package loopfolder

import (
	"errors"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/goccy/go-yaml"
	"github.com/goccy/go-yaml/ast"
	"github.com/goccy/go-yaml/parser"

	"github.com/sogengineer/improvement-loop-skills/internal/distribution/application"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/guard"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

const keys = "https://github.com/sogengineer/improvement-loop-skills/blob/main/skills/improvement-loop/references/config.example.yaml"

var errRefusedByGuards = message.Errorf("設定の値がガードの決まりに合わないので、何も作らなかった。次を直してから、もう一度 loopctl init を流す",
	"Nothing was created, because the guards do not allow some of the settings. Fix these, then run loopctl init again:")

func header() message.Text {
	return message.New(`# 改善ループの設定（loopctl init が作った）。
# 書き換えが効くのは、loopctl runner を初めて流す前まで。始めた後は、loopctl init で次のループを作る。
# ほかのキーと意味: %s
`, `# Settings of the improvement loop (created by loopctl init).
# Changes take effect only until you run loopctl runner for the first time. After that, create the next loop with loopctl init.
# Other keys and what they mean: %s
`, keys)
}

type sheet struct {
	Repo        string       `yaml:"repo"`
	ProjectDir  string       `yaml:"project-dir"`
	MainBranch  string       `yaml:"main-branch"`
	Language    string       `yaml:"language"`
	Summary     string       `yaml:"product-summary,omitempty"`
	AgentsFile  string       `yaml:"agents-file,omitempty"`
	ReportsDir  string       `yaml:"reports-dir"`
	Worktrees   string       `yaml:"worktrees-dir"`
	Prefix      string       `yaml:"worktree-prefix"`
	Prepare     string       `yaml:"prepare-command,omitempty"`
	Check       string       `yaml:"check-command,omitempty"`
	Build       string       `yaml:"build-command,omitempty"`
	Review      string       `yaml:"second-opinion-command,omitempty"`
	Rounds      int          `yaml:"rounds"`
	Themes      int          `yaml:"themes-per-round"`
	CommentRule string       `yaml:"comment-policy-file"`
	UIRules     string       `yaml:"ui-principles-file"`
	Harness     sheetHarness `yaml:"harness"`
}

type sheetHarness struct {
	Runner        sheetRunner `yaml:"runner"`
	BaselineCheck bool        `yaml:"baseline-check"`
	FormalCheck   string      `yaml:"formal-check"`
}

type sheetRunner struct {
	Command string `yaml:"command"`
}

func (f folder) Draft(p application.Plan) (application.Draft, error) {
	draft := application.Draft{Config: p.Config, Reports: p.Reports, Rules: map[string]string{}}
	if p.Previous != nil && p.Previous.Config == p.Config {
		draft.Rewrites = p.Previous
	}
	var err error
	if p.Previous == nil {
		draft.Text, err = f.fresh(p)
	} else {
		draft.Text, err = inherited(p)
	}
	if err != nil {
		return application.Draft{}, err
	}
	var values map[string]any
	if err := yaml.Unmarshal([]byte(draft.Text), &values); err != nil {
		return application.Draft{}, message.Errorf("作る設定を YAML として読めない: %w", "The new settings are not valid YAML: %w", err)
	}
	if problems := guard.Problems(values); len(problems) > 0 {
		return application.Draft{}, message.Errorf("%w\n%s", "%w\n%s", errRefusedByGuards, strings.Join(problems, "\n"))
	}
	for key, from := range map[string]string{"comment-policy-file": f.names.Comments, "ui-principles-file": f.names.Screens} {
		placed := f.placedRule(p.Repo, from)
		if valueText(values, key) != placed || exists(placed) {
			continue
		}
		body, err := fs.ReadFile(f.rules, from)
		if err != nil {
			return application.Draft{}, message.Errorf("決まりのファイルの元を読めない: %w", "Cannot read the original of a rule file: %w", err)
		}
		draft.Rules[placed] = string(body)
		if from == f.names.Screens {
			draft.Rules[placed] = withoutExceptions(string(body))
		}
	}
	return draft, nil
}

func (f folder) placedRule(repo, from string) string {
	return filepath.Join(f.home, reportsDir, repoName(repo)+"-rules", filepath.Base(from))
}

func (f folder) ruleFile(p application.Plan, from string) string {
	if own := filepath.Join(p.Project, ".claude", filepath.Base(from)); exists(own) {
		return own
	}
	return f.placedRule(p.Repo, from)
}

func (f folder) fresh(p application.Plan) (string, error) {
	name := repoName(p.Repo)
	s := sheet{Repo: p.Repo, ProjectDir: p.Project, MainBranch: p.MainBranch, Language: string(p.Language), Summary: strings.Join(strings.Fields(p.Summary), " "),
		ReportsDir: p.Reports, Worktrees: filepath.Join(f.home, "agent-worktrees"), Prefix: name + "-",
		Prepare: p.Prepare.Line(), Check: p.Check.Line(), Build: p.Build.Line(), Review: p.Review, Rounds: p.Rounds, Themes: p.Themes,
		CommentRule: f.ruleFile(p, f.names.Comments), UIRules: f.ruleFile(p, f.names.Screens)}
	for _, agents := range []string{"AGENTS.md", "CLAUDE.md"} {
		if exists(filepath.Join(p.Project, agents)) {
			s.AgentsFile = agents
			break
		}
	}
	// WHY: main の確かめは依存の無い一時のフォルダで回るので、準備が要るリポジトリでは必ず落ちる
	s.Harness = sheetHarness{Runner: sheetRunner{Command: p.Agent}, BaselineCheck: p.Prepare.Line() == "", FormalCheck: "auto"}
	body, err := yaml.Marshal(s)
	if err != nil {
		return "", message.Errorf("設定を組み立てられない: %w", "Cannot put the settings together: %w", err)
	}
	return header().In(p.Language) + string(body), nil
}

// WHY: 例外の節に山かっこの語が残っていると、フックが原則を渡さない
func withoutExceptions(text string) string {
	const heading = "## プロジェクトの例外"
	before, section, found := strings.Cut(text, heading)
	if !found {
		return text
	}
	var out []string
	replaced := false
	for _, line := range strings.Split(section, "\n") {
		if open := strings.Index(line, "<"); open < 0 || !strings.Contains(line[open:], ">") {
			out = append(out, line)
		} else if !replaced {
			out, replaced = append(out, "なし"), true
		}
	}
	return before + heading + strings.Join(out, "\n")
}

// WHY: 返事を待つ間に前の設定が直されることがあり、ここで読み直すと、見せた内容と違う設定を書く
func inherited(p application.Plan) (string, error) {
	prev := p.Previous
	values, err := valuesOf(prev.Config, prev.Text)
	if err != nil {
		return "", err
	}
	var changes [][2]string
	if from := filepath.Clean(prev.Project); p.Project != prev.Project {
		for key := range values {
			if at := valueText(values, key); inside(at, from) {
				changes = append(changes, [2]string{key, p.Project + strings.TrimPrefix(at, from)})
			}
		}
		// WHY: 前の値に /./ などが混じると上の照らしから漏れ、前の本体を指したままになる
		changes = append(changes, [2]string{"project-dir", p.Project})
	}
	if p.Config != prev.Config {
		changes = append(changes, [2]string{"reports-dir", p.Reports})
		requests := valueText(values, "requests-dir")
		if requests != "" && inside(filepath.Clean(requests), filepath.Clean(prev.Reports)) {
			changes = append(changes, [2]string{"requests-dir", ""})
		}
		if valueText(values, "loop-name") != "" {
			changes = append(changes, [2]string{"loop-name", ""})
		}
	}
	for _, c := range [][3]string{{"prepare-command", prev.Prepare, p.Prepare.Line()}, {"check-command", prev.Check, p.Check.Line()},
		{"build-command", prev.Build, p.Build.Line()}, {"language", string(prev.Language), string(p.Language)}} {
		if c[1] != c[2] {
			changes = append(changes, [2]string{c[0], c[2]})
		}
	}
	return rewritten(prev.Text, values, changes)
}

// WHY: 組み直して書くと、人が書いたコメントと init の知らないキーが消える
func rewritten(text string, values map[string]any, changes [][2]string) (string, error) {
	if len(changes) == 0 {
		return text, nil
	}
	file, err := parser.ParseBytes([]byte(text), parser.ParseComments)
	if err != nil {
		return "", message.Errorf("前の設定を YAML として読めない: %w", "The previous settings are not valid YAML: %w", err)
	}
	added := ""
	for _, c := range changes {
		if _, written := values[c[0]]; !written {
			line, err := yaml.Marshal(map[string]string{c[0]: c[1]})
			if err != nil {
				return "", message.Errorf("%s を書けない: %w", "Cannot write %s: %w", c[0], err)
			}
			added += string(line)
		} else if err := swap(file, c[0], c[1]); err != nil {
			return "", message.Errorf("前の設定の %s を替えられない: %w", "Cannot replace %s in the previous settings: %w", c[0], err)
		}
	}
	return strings.TrimRight(file.String(), "\n") + "\n" + added, nil
}

// WHY: 行末のコメントは値の節に付いているので、写さずに値を差し替えると消える
func swap(file *ast.File, key, value string) error {
	path := (&yaml.PathBuilder{}).Root().Child(key).Build()
	old, err := path.FilterFile(file)
	if err != nil {
		return err
	}
	fresh, err := yaml.ValueToNode(value)
	if err != nil {
		return err
	}
	return errors.Join(fresh.SetComment(old.GetComment()), path.ReplaceWithNode(file, fresh))
}

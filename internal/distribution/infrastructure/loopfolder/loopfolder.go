//declscope:core

package loopfolder

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/goccy/go-yaml"

	"github.com/sogengineer/improvement-loop-skills/internal/board/infrastructure/source"
	"github.com/sogengineer/improvement-loop-skills/internal/distribution/application"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/engine"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/settings"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/stepfile"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/oslock"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/recordfile"
)

const (
	configName = "config.yaml"
	reportsDir = "agent-reports"
)

var (
	errTaken   = errors.New("別の loopctl init が、先に同じ番号のループを作った。もう一度 loopctl init を流す")
	errStarted = errors.New("作っている間に、このループが始まった。もう一度 loopctl init を流すと、次のループを作る")
)

type folder struct {
	home  string
	rules fs.FS
	names RuleNames
}

type RuleNames struct{ Comments, Screens string }

func NewLoopFolder(home string, rules fs.FS, names RuleNames) application.LoopFolder {
	return folder{home: home, rules: rules, names: names}
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func inside(path, dir string) bool { return strings.HasPrefix(path+"/", dir+"/") }

func readValues(config string) (string, map[string]any, error) {
	raw, err := os.ReadFile(config)
	if err != nil {
		return "", nil, fmt.Errorf("設定を読めない: %w", err)
	}
	var values map[string]any
	if err := yaml.Unmarshal(raw, &values); err != nil {
		return "", nil, fmt.Errorf("設定を YAML として読めない（%s）: %w", config, err)
	}
	return string(raw), values, nil
}

func valueText(values map[string]any, key string) string {
	text, _ := values[key].(string) // WHY: 無いキーと文字列でない値は、書いていないのと同じに読む
	return strings.TrimSpace(text)
}

func (f folder) Previous(config string) (application.Previous, bool, error) {
	if !exists(config) {
		return application.Previous{}, false, nil
	}
	s, err := settings.Read(config)
	if err != nil {
		return application.Previous{}, false, fmt.Errorf("前の設定 %s を読めない。直してから、もう一度 loopctl init を流す: %w", config, err)
	}
	_, values, err := readValues(config)
	if err != nil {
		return application.Previous{}, false, err
	}
	entries, err := recordfile.NewRecordReader(settings.Record(s.Loop)).Entries()
	return application.Previous{Config: config, Reports: filepath.Dir(s.Loop), Repo: valueText(values, "repo"), Project: s.Project,
		MainBranch: s.MainBranch, Prepare: s.PrepareCommand, Check: s.CheckCommand, Build: s.BuildCommand,
		Review: valueText(values, "second-opinion-command"), Agent: s.Agent, Rounds: s.Rounds, Themes: s.ThemesPerRound,
		Started: err != nil || len(entries) > 0, Finished: err == nil && engine.Finished(entries),
		Running: oslock.Held(oslock.RunnerLock(s.Loop))}, true, nil
}

func repoName(repo string) string {
	_, name, _ := strings.Cut(repo, "/")
	return name
}

func (f folder) Place(repo string) (string, string, error) {
	base := filepath.Join(f.home, reportsDir)
	entries, err := os.ReadDir(base)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", "", fmt.Errorf("%s を読めない: %w", base, err)
	}
	last := 0
	for _, e := range entries {
		rest, found := strings.CutPrefix(e.Name(), repoName(repo)+"-")
		if n, err := strconv.Atoi(rest); found && err == nil && n > last {
			last = n
		}
	}
	reports := filepath.Join(base, repoName(repo)+"-"+strconv.Itoa(last+1))
	return reports, filepath.Join(reports, configName), nil
}

// WHY: 返事と仕上げを待つ間に、別の init が同じ番号を使うことも、runner がこのループを始めることもある
func (f folder) claim(draft application.Draft) error {
	if draft.Rewrites {
		prev, _, err := f.Previous(draft.Config)
		if err == nil && prev.Started {
			return errStarted
		}
		return err
	}
	err := os.MkdirAll(filepath.Dir(draft.Reports), 0o700)
	if err == nil {
		err = os.Mkdir(draft.Reports, 0o700)
	}
	switch {
	case errors.Is(err, fs.ErrExist):
		return errTaken
	case err != nil:
		return fmt.Errorf("ループのフォルダを作れない: %w", err)
	}
	return nil
}

func (f folder) Write(draft application.Draft) error {
	if err := f.claim(draft); err != nil {
		return err
	}
	for path, body := range draft.Rules {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return fmt.Errorf("決まりのファイルのフォルダを作れない: %w", err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			return fmt.Errorf("決まりのファイルを書けない: %w", err)
		}
	}
	if err := os.MkdirAll(filepath.Join(draft.Reports, "requests"), 0o700); err != nil {
		return fmt.Errorf("受け箱を作れない: %w", err)
	}
	config, err := filepath.EvalSymlinks(draft.Config)
	if err != nil {
		config = draft.Config // WHY: 新しいループの設定はまだ無いので、リンクを辿れない
	}
	if err := stepfile.Replace(config, []byte(draft.Text)); err != nil {
		return err
	}
	if _, err := settings.Read(draft.Config); err != nil {
		return fmt.Errorf("書いた設定を読み直せない: %w", err)
	}
	return nil
}

// WHY: Loop Board は渡したフォルダの1つ下の config.yaml を並べるので、ループの親を足す
func (f folder) Register(config string) error {
	return source.AddLoops(filepath.Dir(filepath.Dir(config)))
}

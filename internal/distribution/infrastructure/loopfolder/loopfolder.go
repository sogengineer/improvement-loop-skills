//declscope:core

package loopfolder

import (
	"errors"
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
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/oslock"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/recordfile"
)

const (
	configName = "config.yaml"
	reportsDir = "agent-reports"
)

var (
	errTaken = message.Errorf("別の loopctl init が、先に同じ番号のループを作った。もう一度 loopctl init を流す",
		"Another loopctl init created a loop with this number first. Run loopctl init again.")
	errChanged = message.Errorf("内容を見せた後に、このループの設定が変わったか、ループが始まった。もう一度 loopctl init を流す",
		"After you were shown the settings, they changed or the loop started. Run loopctl init again.")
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
		return "", nil, message.Errorf("設定を読めない: %w", "Cannot read the settings: %w", err)
	}
	values, err := valuesOf(config, string(raw))
	return string(raw), values, err
}

func valuesOf(config, text string) (map[string]any, error) {
	var values map[string]any
	if err := yaml.Unmarshal([]byte(text), &values); err != nil {
		return nil, message.Errorf("設定を YAML として読めない（%s）: %w", "The settings are not valid YAML (%s): %w", config, err)
	}
	return values, nil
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
		return application.Previous{}, false, message.Errorf("前の設定 %s を読めない。直してから、もう一度 loopctl init を流す: %w",
			"Cannot read the previous settings %s. Fix them, then run loopctl init again: %w", config, err)
	}
	text, values, err := readValues(config)
	if err != nil {
		return application.Previous{}, false, err
	}
	entries, err := recordfile.NewRecordReader(settings.Record(s.Loop)).Entries()
	return application.Previous{Config: config, Reports: filepath.Dir(s.Loop), Repo: valueText(values, "repo"), Project: s.Project,
		MainBranch: s.MainBranch, Prepare: s.PrepareCommand, Check: s.CheckCommand, Build: s.BuildCommand,
		Review: valueText(values, "second-opinion-command"), Agent: s.Agent, Rounds: s.Rounds, Themes: s.ThemesPerRound,
		Started: err != nil || len(entries) > 0, Finished: err == nil && engine.Finished(entries),
		Running: oslock.Held(oslock.RunnerLock(s.Loop)), Language: s.Language, Text: text}, true, nil
}

func repoName(repo string) string {
	_, name, _ := strings.Cut(repo, "/")
	return name
}

func (f folder) Place(repo string) (string, string, error) {
	base := filepath.Join(f.home, reportsDir)
	entries, err := os.ReadDir(base)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", "", message.Errorf("%s を読めない: %w", "Cannot read %s: %w", base, err)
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

// WHY: 返事と仕上げを待つ間に、別の init が同じ番号を使うことも、設定が直されることも、ループが始まることもある
func (f folder) claim(draft application.Draft) error {
	if draft.Rewrites != nil {
		now, _, err := f.Previous(draft.Config)
		if err == nil && now != *draft.Rewrites {
			return errChanged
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
		return message.Errorf("ループのフォルダを作れない: %w", "Cannot create the folder of the loop: %w", err)
	}
	return nil
}

func (f folder) Write(draft application.Draft) error {
	if err := f.claim(draft); err != nil {
		return err
	}
	for path, body := range draft.Rules {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return message.Errorf("決まりのファイルのフォルダを作れない: %w", "Cannot create the folder for the rule files: %w", err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			return message.Errorf("決まりのファイルを書けない: %w", "Cannot write a rule file: %w", err)
		}
	}
	if err := os.MkdirAll(filepath.Join(draft.Reports, "requests"), 0o700); err != nil {
		return message.Errorf("受け箱を作れない: %w", "Cannot create the request inbox: %w", err)
	}
	config, err := filepath.EvalSymlinks(draft.Config)
	if err != nil {
		config = draft.Config // WHY: 新しいループの設定はまだ無いので、リンクを辿れない
	}
	if err := source.ReplaceFile(config, []byte(draft.Text)); err != nil {
		return err
	}
	if _, err := settings.Read(draft.Config); err != nil {
		return message.Errorf("書いた設定を読み直せない: %w", "Cannot read back the settings just written: %w", err)
	}
	return nil
}

// WHY: Loop Board は渡したフォルダの1つ下の config.yaml を並べるので、ループの親を足す
func (f folder) Register(config string) error {
	return source.AddLoops(filepath.Dir(filepath.Dir(config)))
}

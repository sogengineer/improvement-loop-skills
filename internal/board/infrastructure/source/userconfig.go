//declscope:core

package source

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardview"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/oslock"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/userdir"
)

type userConfig struct {
	Loops []string `json:"loops"`
	Repos map[string]struct {
		Project string `json:"project"`
		Approve any    `json:"approve"`
	} `json:"repos"`
	// WHY: 形の違いで設定の全部を読めなくしないように、使う時に読む
	VoiceEngine     json.RawMessage `json:"voiceEngine"`
	FilmBrowser     json.RawMessage `json:"filmBrowser"`
	FilmClaudeToken json.RawMessage `json:"filmClaudeToken"`
}

func userConfigPath() (string, error) {
	base, err := userdir.Base("XDG_CONFIG_HOME", ".config")
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "improvement-loop", "board.json"), nil
}

// WHY: 後の版が欄を足すので、知らない欄は断らない
func readUserConfig() (userConfig, error) {
	path, err := userConfigPath()
	if err != nil {
		return userConfig{}, err
	}
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return userConfig{}, nil
	}
	var out userConfig
	if err == nil {
		err = json.Unmarshal(raw, &out)
	}
	if err != nil {
		return userConfig{}, message.Errorf("利用者の設定を読めないので、無いものとして扱う: %w", "Cannot read the user settings, so treating them as absent: %w", err)
	}
	return out, nil
}

// WHY: 起こすコマンドは利用者の設定だけから読む。画面から書けると、任意のコマンドが起きる
func VoiceEngine() ([]string, error) {
	var words []string
	user, err := readUserConfig()
	if err == nil && len(user.VoiceEngine) > 0 {
		err = json.Unmarshal(user.VoiceEngine, &words)
	}
	if err != nil {
		return nil, message.Errorf("利用者の設定の voiceEngine を、字の並びとして読めない: %w", "Cannot read voiceEngine in the user settings as a list of strings: %w", err)
	}
	return words, nil
}

func FilmBrowser() string {
	var path string
	user, err := readUserConfig()
	if err != nil || json.Unmarshal(user.FilmBrowser, &path) != nil {
		return ""
	}
	return path
}

// WHY: 環境変数から読むと、シェルに書かせることになり、ふだんの claude のログインが置き換わる
func FilmClaudeToken() string {
	var token string
	user, err := readUserConfig()
	if err != nil || json.Unmarshal(user.FilmClaudeToken, &token) != nil {
		return ""
	}
	return strings.TrimSpace(token)
}

// WHY: 読めない・知らない値まで要らないと数えると、設定が壊れただけで Approve なしでマージできる
func approveMode(value any) string {
	if value == boardview.ApproveOptional {
		return boardview.ApproveOptional
	}
	return boardview.ApproveRequired
}

func ApproveNeeded(repo string) bool {
	user, err := readUserConfig()
	return err != nil || approveMode(user.Repos[repo].Approve) == boardview.ApproveRequired
}

func SetApprove(repo, mode string) error {
	if mode != boardview.ApproveRequired && mode != boardview.ApproveOptional {
		return message.Errorf("approve の値は required か optional: %q", "approve must be required or optional: %q", mode)
	}
	return editUserConfig(func(fields map[string]json.RawMessage) error {
		var repos map[string]map[string]json.RawMessage
		key := fieldOf(fields, "repos")
		if raw, has := fields[key]; has {
			if err := json.Unmarshal(raw, &repos); err != nil {
				return message.Errorf("利用者の設定の repos を読めないので、書かない: %w", "Cannot read repos in the user settings, so not writing: %w", err)
			}
		}
		// WHY: null を読むと map が nil になり、次の代入で落ちる
		if repos == nil {
			repos = map[string]map[string]json.RawMessage{}
		}
		if repos[repo] == nil {
			repos[repo] = map[string]json.RawMessage{}
		}
		repos[repo][fieldOf(repos[repo], "approve")] = json.RawMessage(`"` + mode + `"`)
		var err error
		fields[key], err = json.Marshal(repos)
		return err
	})
}

func AddLoops(dir string) error {
	if dir == "" {
		return message.Errorf("足すループのフォルダの指定が無い", "No loop folder to add was given")
	}
	added, err := filepath.Abs(dir)
	if err != nil {
		return message.Errorf("ループのフォルダの場所を引けない: %w", "Cannot resolve the loop folder: %w", err)
	}
	return editUserConfig(func(fields map[string]json.RawMessage) error {
		var loops []string
		key := fieldOf(fields, "loops")
		if raw, has := fields[key]; has {
			if err := json.Unmarshal(raw, &loops); err != nil {
				return message.Errorf("利用者の設定の loops を読めないので、書かない: %w", "Cannot read loops in the user settings, so not writing: %w", err)
			}
		}
		if slices.ContainsFunc(loops, func(have string) bool { return filepath.Clean(have) == added }) {
			return nil
		}
		raw, err := json.Marshal(append(loops, added))
		fields[key] = raw
		return err
	})
}

// WHY: 読む側は大文字と小文字を分けない。別の欄として足すと、前からある値が読まれなくなる
func fieldOf(fields map[string]json.RawMessage, key string) string {
	if _, exact := fields[key]; exact {
		return key
	}
	for name := range fields {
		if strings.EqualFold(name, key) {
			return name
		}
	}
	return key
}

// WHY: userConfig の型で書き戻すと知らない欄が消える。ロックが無いと、同時の書き込みの片方が消える
func editUserConfig(change func(map[string]json.RawMessage) error) error {
	path, err := userConfigPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return message.Errorf("利用者の設定のフォルダを作れない: %w", "Cannot create the user settings folder: %w", err)
	}
	lock, err := oslock.Hold(path + ".lock")
	if err != nil {
		return err
	}
	defer func() {
		_ = lock.Close() // WHY: 閉じられなくても、プロセスが終われば OS がロックを外す
	}()
	// WHY: リンクのまま置き換えると、リンクが普通のファイルになり、指していた先が古いまま残る
	target, err := filepath.EvalSymlinks(path)
	if err == nil {
		path = target
	} else if _, found := os.Lstat(path); found == nil {
		return message.Errorf("利用者の設定のリンクの先を開けないので、書かない: %w", "Cannot open the target of the user settings link, so not writing: %w", err)
	}
	fields := map[string]json.RawMessage{}
	raw, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(raw, &fields)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return message.Errorf("利用者の設定を読めないので、書かない: %w", "Cannot read the user settings, so not writing: %w", err)
	}
	if fields == nil {
		fields = map[string]json.RawMessage{}
	}
	if err := change(fields); err != nil {
		return err
	}
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(fields); err != nil {
		return message.Errorf("利用者の設定を組み立てられない: %w", "Cannot assemble the user settings: %w", err)
	}
	return ReplaceFile(path, out.Bytes())
}

// WHY: 上書きの途中で止まると、設定が欠けたまま残る。CreateTemp の許可は 0600
func ReplaceFile(path string, body []byte) error {
	work, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+"-*")
	if err != nil {
		return message.Errorf("%s を書けない: %w", "Cannot write %s: %w", path, err)
	}
	defer func() {
		_ = os.Remove(work.Name()) // WHY: 置き換えた後は無い。残っても次の書き込みは別の名を使う
	}()
	_, wrote := work.Write(body)
	if err := errors.Join(wrote, work.Sync(), work.Close()); err != nil {
		return message.Errorf("%s を書けない: %w", "Cannot write %s: %w", path, err)
	}
	if err := os.Rename(work.Name(), path); err != nil {
		return message.Errorf("%s を置き換えられない: %w", "Cannot replace %s: %w", path, err)
	}
	return nil
}

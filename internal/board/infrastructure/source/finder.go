//declscope:core

package source

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/goccy/go-yaml"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardview"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/settings"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

const (
	keyChars    = 12
	localRepo   = "local:"
	githubBase  = "https://github.com/"
	configName  = "config.yaml"
	userNotices = "user"
)

var ErrNoLoops = message.Errorf("並べるループの指定が無い", "No loops to list were given")

// WHY: 読むたびに並べ直すので、前に読めた物と控えは Finder が持ち越す
type Finder struct {
	Configs, Dirs []string
	Log           io.Writer
	// WHY: 出力に書く知らせの言語。空なら日本語
	Language message.Language

	mu      sync.Mutex
	git     gitCache
	github  githubNames
	known   map[string]*found
	noticed notices
}

type found struct {
	source *Source
	loop   boardview.Loop
}

type notices struct {
	mu   sync.Mutex
	last map[string]string
}

// WHY: 画面は数秒おきに読むので、同じ理由を毎回書くと出力が埋まる
func (n *notices) say(log io.Writer, about, text string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.last == nil {
		n.last = map[string]string{}
	}
	if n.last[about] != text && text != "" {
		_, _ = fmt.Fprintln(log, text) // WHY: 書けないときは知らせる先が無い
	}
	n.last[about] = text
}

func (f *Finder) user() userConfig {
	user, err := readUserConfig()
	text := ""
	if err != nil {
		text = message.FromError(err).In(f.Language)
	}
	f.noticed.say(f.Log, userNotices, text)
	return user
}

func (f *Finder) dirs(user userConfig) []string {
	if len(f.Configs) == 0 && len(f.Dirs) == 0 {
		return user.Loops
	}
	return f.Dirs
}

func (f *Finder) Check() error {
	dirs := f.dirs(f.user())
	if len(f.Configs) == 0 && len(dirs) == 0 {
		return ErrNoLoops
	}
	for _, dir := range dirs {
		if _, err := os.ReadDir(dir); err != nil {
			return message.Errorf("ループのフォルダを読めない: %w", "Cannot read the loop folder: %w", err)
		}
	}
	return nil
}

func (f *Finder) List() []boardview.LoopSource {
	f.mu.Lock()
	defer f.mu.Unlock()
	// WHY: GitHub を待つ上限を相手ごとに持つと、画面の1回の読みがリポジトリの数だけ延びる
	ctx, cancel := context.WithTimeout(context.Background(), githubLimit)
	defer cancel()
	user := f.user()
	explicit := map[string]bool{}
	for _, config := range f.Configs {
		explicit[filepath.Clean(config)] = true
	}
	for _, dir := range f.dirs(user) {
		f.scan(dir, explicit)
	}
	f.keep(f.dirs(user), explicit)
	var out []boardview.LoopSource
	for _, config := range unique(explicit) {
		if l, ok := f.list(ctx, config, explicit[config], user); ok {
			out = append(out, l)
		}
	}
	return out
}

// WHY: 返すのは渡された字のまま。実体に替えると、OS に登録したランナーを設定の場所で見分けられない
func unique(explicit map[string]bool) []string {
	configs := make([]string, 0, len(explicit))
	for config := range explicit {
		configs = append(configs, config)
	}
	slices.Sort(configs)
	kept := map[string]string{}
	for _, config := range configs {
		target := resolved(config)
		if other, ok := kept[target]; !ok || explicit[config] && !explicit[other] {
			kept[target] = config
		}
	}
	out := make([]string, 0, len(kept))
	for _, config := range kept {
		out = append(out, config)
	}
	slices.Sort(out)
	return out
}

func resolved(config string) string {
	absolute, err := filepath.Abs(config)
	if err != nil {
		absolute = config
	}
	target, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		return absolute
	}
	return target
}

// WHY: --config と同じ場所は true のまま残す。false で上書きすると、読めないときに黙って消える
func (f *Finder) scan(dir string, into map[string]bool) {
	entries, err := os.ReadDir(dir)
	text := ""
	if err != nil {
		text = message.New("ループのフォルダを読めない: %s", "Cannot read the loop folder: %s", err).In(f.Language)
	}
	f.noticed.say(f.Log, dir, text)
	for _, e := range entries {
		config, err := filepath.Abs(filepath.Join(dir, e.Name(), configName))
		if err != nil {
			continue
		}
		if _, err := os.Stat(config); err == nil && !into[config] {
			into[config] = false
		}
	}
}

// WHY: 読めないだけのループを外すと、対応待ちが黙って画面から消える
func (f *Finder) keep(dirs []string, into map[string]bool) {
	asked := map[string]bool{}
	for _, dir := range dirs {
		if abs, err := filepath.Abs(dir); err == nil {
			asked[abs] = true
		}
	}
	for config := range f.known {
		if _, listed := into[config]; listed || !asked[filepath.Dir(filepath.Dir(config))] {
			continue
		}
		if _, err := os.Stat(config); errors.Is(err, fs.ErrNotExist) {
			delete(f.known, config)
		} else {
			into[config] = false
		}
	}
}

// WHY: フォルダの中には古い形のループが多いので、一度も読めていない物は黙って飛ばす
func (f *Finder) list(ctx context.Context, config string, explicit bool, user userConfig) (boardview.LoopSource, bool) {
	known := f.known[config]
	given, err := settings.Read(config)
	if err != nil {
		if explicit || known != nil {
			f.noticed.say(f.Log, config, f.unreadable(config, err))
		}
		if known == nil {
			return boardview.LoopSource{}, false
		}
		return boardview.LoopSource{Loop: known.loop, Config: config, Read: func() (boardview.Snapshot, error) {
			return boardview.Snapshot{}, err
		}}, true
	}
	if _, err := os.Stat(settings.Record(given.Loop)); err != nil && !explicit && (known == nil || errors.Is(err, fs.ErrNotExist)) {
		return boardview.LoopSource{}, false
	}
	if known == nil {
		known = &found{}
		if f.known == nil {
			f.known = map[string]*found{}
		}
		f.known[config] = known
	}
	// WHY: 設定でなくループごとに作る。設定の指すループが途中で替わっても、選んだループだけを読み書きする
	if known.source == nil || known.source.Loop != given.Loop {
		known.source = &Source{Loop: given.Loop, git: &f.git}
	}
	known.loop = f.head(ctx, config, given, user)
	from := known.source
	return boardview.LoopSource{Loop: known.loop, Config: config, Subjects: from.Subjects, Conflicts: from.Conflicts, Place: from.Place, Cancel: from.Cancel, Talk: from.Talk, Read: func() (boardview.Snapshot, error) {
		snap, err := from.Read()
		text := ""
		if err != nil {
			text = f.unreadable(config, err)
		}
		f.noticed.say(f.Log, config, text)
		return snap, err
	}}, true
}

func (f *Finder) unreadable(config string, err error) string {
	return message.New("ループを読めない: %s: %v", "Cannot read the loop: %s: %v", config, err).In(f.Language)
}

func (f *Finder) head(ctx context.Context, config string, given settings.Settings, user userConfig) boardview.Loop {
	project, branch, talks := given.Project, given.MainBranch, false
	if pinned, err := settings.Read(settings.Pinned(given.Loop)); err == nil {
		project, branch, talks = pinned.Project, pinned.MainBranch, opensTalk(pinned)
	}
	// WHY: 設定の指すループが替わっても key が同じだと、古い画面の操作が別のループに届く
	out := boardview.Loop{Key: digest(config + "\x00" + given.Loop), Name: loopName(config), Talks: talks}
	if _, base := f.git.read(project, branch); base != "" {
		full := f.github.of(ctx, strings.TrimPrefix(base, githubBase))
		out.Repo = boardview.Label{ID: full, Name: path.Base(full)}
	} else {
		absolute, err := filepath.Abs(project)
		if err != nil {
			absolute = project
		}
		out.Repo = boardview.Label{ID: localRepo + digest(absolute), Name: filepath.Base(absolute)}
	}
	out.Approve, out.Project = approveMode(user.Repos[out.Repo.ID].Approve), out.Repo
	if name := strings.TrimSpace(user.Repos[out.Repo.ID].Project); name != "" {
		out.Project = boardview.Label{ID: name, Name: name}
	}
	return out
}

// WHY: 始めた後に人が替えられるように、写しでなく渡された設定から読む。エンジンは使わないので settings に足さない
func loopName(config string) *string {
	var f struct {
		Name string `yaml:"loop-name"`
	}
	raw, err := os.ReadFile(config)
	if err != nil || yaml.Unmarshal(raw, &f) != nil || strings.TrimSpace(f.Name) == "" {
		return nil
	}
	name := strings.TrimSpace(f.Name)
	return &name
}

func digest(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])[:keyChars]
}

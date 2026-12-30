//declscope:core

package guards

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

// WHY: 本物の CLI は入れると enabledPlugins に真を書くので、替え玉も同じに書く
type fakeAgent struct {
	roots        map[string]string
	installed    bool
	installCode  int
	cliWorks     bool
	installTakes bool
	tracked      bool
	files        map[string]map[string]any
	unreadable   map[string]string
	race         func(n int, kind string, files map[string]map[string]any)
	calls        []string
	count        int
}

func newFake() *fakeAgent {
	return &fakeAgent{roots: map[string]string{}, installed: true, cliWorks: true, installTakes: true, files: map[string]map[string]any{}, unreadable: map[string]string{}}
}

func cloneJSON(m map[string]any) map[string]any {
	body, err := json.Marshal(m)
	if err != nil {
		panic(err)
	}
	var out map[string]any
	if err := json.Unmarshal(body, &out); err != nil {
		panic(err)
	}
	if out == nil {
		out = map[string]any{}
	}
	return out
}

func (f *fakeAgent) gate(kind, arg string) {
	if f.race != nil {
		f.race(f.count, kind, f.files)
	}
	f.count++
	f.calls = append(f.calls, kind+" "+arg)
}

func (f *fakeAgent) kinds() []string {
	out := make([]string, len(f.calls))
	for i, c := range f.calls {
		out[i] = c[:indexSpace(c)]
	}
	return out
}

func indexSpace(s string) int {
	for i, c := range s {
		if c == ' ' {
			return i
		}
	}
	return len(s)
}

func (f *fakeAgent) args(kind string) []string {
	var out []string
	for _, c := range f.calls {
		if c[:indexSpace(c)] == kind {
			out = append(out, c[indexSpace(c)+1:])
		}
	}
	return out
}

func (f *fakeAgent) MainRoot(project string) (string, bool) {
	f.gate("root", project)
	if root, ok := f.roots[project]; ok {
		return root, root != ""
	}
	return project, true
}

func (f *fakeAgent) read(path string) (map[string]any, error) {
	if why, bad := f.unreadable[path]; bad {
		return nil, errors.New(why)
	}
	return cloneJSON(f.files[path]), nil
}

func (f *fakeAgent) ReadSettings(path string) (map[string]any, error) {
	f.gate("read", path)
	return f.read(path)
}

func (f *fakeAgent) KeepOutOfGit(root, relative string) error {
	f.gate("exclude", filepath.Join(root, relative))
	if f.tracked {
		return fmt.Errorf("%s を git が追跡している（替え玉）", relative)
	}
	return nil
}

func (f *fakeAgent) WithFreshRead(path, scratch string, act func(map[string]any)) error {
	f.gate("fresh", scratch)
	current, err := f.read(path)
	if err != nil {
		return err
	}
	act(current)
	return nil
}

func (f *fakeAgent) ChangeSettings(path, scratch string, change func(map[string]any) map[string]any) error {
	f.gate("scratch", scratch)
	current, err := f.read(path)
	if err != nil {
		return err
	}
	if after := change(current); after != nil {
		f.calls = append(f.calls, "write "+path)
		f.files[path] = cloneJSON(after)
	}
	return nil
}

func (f *fakeAgent) enabledIn(plugin string) bool {
	for _, data := range f.files {
		if plugins, ok := data["enabledPlugins"].(map[string]any); ok && plugins[plugin] == true {
			return true
		}
	}
	return false
}

func (f *fakeAgent) PluginEnabled(cwd, plugin string) bool {
	f.gate("enabled", cwd)
	return f.cliWorks && f.installed && f.enabledIn(plugin)
}

func (f *fakeAgent) InstallPlugin(cwd, plugin string) (int, message.Text) {
	f.calls = append(f.calls, "install "+cwd)
	if f.installCode != 0 {
		return f.installCode, message.New("入れられない（替え玉）", "cannot install (fake)")
	}
	if !f.installTakes {
		return 0, message.New("入れたと答えたが効かない（替え玉）", "answered installed but not in effect (fake)")
	}
	f.installed = true
	path := filepath.Join(cwd, settingsLocal)
	data := f.files[path]
	if data == nil {
		data = map[string]any{}
		f.files[path] = data
	}
	plugins, ok := data["enabledPlugins"].(map[string]any)
	if !ok {
		plugins = map[string]any{}
		data["enabledPlugins"] = plugins
	}
	plugins[plugin] = true
	return 0, message.New("入れた（替え玉）", "installed (fake)")
}

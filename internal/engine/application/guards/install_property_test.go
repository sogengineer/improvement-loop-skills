//declscope:core

package guards

import (
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"pgregory.net/rapid"
)

var scopeKeys = []string{"LOOP_ALLOWED_DIRS", "LOOP_REPO", "LOOP_ALLOW_MERGE", "LOOP_ALLOW_ISSUES"}

type installCase struct {
	project      string
	existing     map[string]any
	installed    bool
	cliWorks     bool
	installCode  int
	installTakes bool
	tracked      bool
	intrude      bool
	turnOffAt    int
}

func drawExisting(t *rapid.T, project string) map[string]any {
	existing := map[string]any{"other": map[string]any{"deep": []any{"a"}}}
	odd := []any{false, "true", float64(1), nil, "1", "/*:/w/main", "other/repo"}
	switch rapid.IntRange(0, 9).Draw(t, "plugins-kind") {
	case 0, 1:
	case 2:
		existing["enabledPlugins"] = nil
	default:
		plugins := map[string]any{"UNRELATED": true}
		switch rapid.IntRange(0, 3).Draw(t, "plugin-have") {
		case 0:
			plugins[testPlugin] = true
		case 1:
			plugins[testPlugin] = false
		}
		existing["enabledPlugins"] = plugins
	}
	switch rapid.IntRange(0, 9).Draw(t, "env-kind") {
	case 0, 1, 2:
	case 3:
		existing["env"] = rapid.SampledFrom([]any{nil, "text", []any{"x"}}).Draw(t, "env-odd")
	default:
		env := map[string]any{"UNRELATED": "keep"}
		for key, value := range wantEnv(project) {
			switch rapid.IntRange(0, 3).Draw(t, key) {
			case 0:
				env[key] = value
			case 1:
				env[key] = rapid.SampledFrom(odd).Draw(t, key+"-odd")
			}
		}
		existing["env"] = env
	}
	switch rapid.IntRange(0, 4).Draw(t, "perm-kind") {
	case 0:
	case 1:
		existing["permissions"] = map[string]any{"deny": "Read(.env)"}
	default:
		deny := []any{"keep-me"}
		for _, item := range []string{"Read(.env)", "Bash(git push * main)"} {
			if rapid.Bool().Draw(t, item) {
				deny = append(deny, item)
			}
		}
		existing["permissions"] = map[string]any{"allow": []any{"Bash(python3 -)"}, "deny": deny}
	}
	return existing
}

func drawCase(t *rapid.T) installCase {
	project := rapid.SampledFrom([]string{testRoot, "/wt/loop-a"}).Draw(t, "project")
	return installCase{project: project, existing: drawExisting(t, project), installed: rapid.Bool().Draw(t, "installed"),
		cliWorks: rapid.IntRange(0, 6).Draw(t, "cli") > 0, installCode: rapid.SampledFrom([]int{0, 0, 0, 1}).Draw(t, "code"),
		installTakes: rapid.IntRange(0, 4).Draw(t, "takes") > 0, tracked: rapid.IntRange(0, 9).Draw(t, "tracked") == 0,
		intrude: rapid.Bool().Draw(t, "intrude"), turnOffAt: rapid.SampledFrom([]int{-1, -1, 0, 1, 2, 4, 5, 6, 7}).Draw(t, "off")}
}

func (c installCase) agent() *fakeAgent {
	f := newFake()
	f.roots[c.project] = testRoot
	f.installed, f.cliWorks, f.installCode, f.installTakes, f.tracked = c.installed, c.cliWorks, c.installCode, c.installTakes, c.tracked
	f.files[testSettingsPath] = cloneJSON(c.existing)
	f.race = func(n int, _ string, files map[string]map[string]any) {
		data := files[testSettingsPath]
		if c.intrude && n == 3 {
			data["INTRUDED"] = float64(1)
		}
		if n == c.turnOffAt {
			plugins, ok := data["enabledPlugins"].(map[string]any)
			if !ok {
				plugins = map[string]any{}
			}
			plugins[testPlugin] = false
			data["enabledPlugins"] = plugins
			f.calls = append(f.calls, "human_off "+testSettingsPath)
		}
	}
	return f
}

func conflictOf(existing map[string]any) bool {
	if plugins, ok := existing["enabledPlugins"]; ok {
		m, isMap := plugins.(map[string]any)
		if !isMap {
			return true
		}
		if now, has := m[testPlugin]; has && now != true {
			return true
		}
	}
	return scopeDiffers(existing)
}

func scopeDiffers(existing map[string]any) bool {
	env, has := existing["env"]
	if !has {
		return false
	}
	table, ok := env.(map[string]any)
	if !ok {
		return true
	}
	want := wantEnv(existing["project"].(string))
	for _, key := range scopeKeys {
		if now, found := table[key]; found && now != want[key] {
			return true
		}
	}
	return false
}

func withProject(c installCase) map[string]any {
	out := cloneJSON(c.existing)
	out["project"] = c.project
	return out
}

func TestInstallRulesHoldForAnyExistingSettings(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		c := drawCase(t)
		f := c.agent()
		report := run(f, c.project)
		kinds := f.kinds()

		plugins, _ := c.existing["enabledPlugins"].(map[string]any)
		enabledBefore := c.cliWorks && c.installed && plugins[testPlugin] == true
		conflict := conflictOf(withProject(c))
		humanOff := slices.Contains(kinds, "human_off")
		installs := f.args("install")
		if len(installs) > 1 {
			t.Fatalf("2回入れた: %v", f.calls)
		}
		if !humanOff && len(installs) == 1 != (!conflict && !c.tracked && !enabledBefore) {
			t.Fatalf("入れた回数 %d（食い違い=%v 追跡=%v 効いていた=%v）: %v", len(installs), conflict, c.tracked, enabledBefore, f.calls)
		}
		if i := slices.Index(kinds, "human_off"); i >= 0 && slices.Contains(kinds[i:], "install") {
			t.Fatalf("人が切った後に入れた: %v", f.calls)
		}
		for _, cwd := range installs {
			if cwd != testRoot {
				t.Fatalf("本体の根でない所で入れた: %v", installs)
			}
		}
		for _, cwd := range f.args("enabled") {
			if cwd != c.project {
				t.Fatalf("project-dir でない所で確かめた: %v", f.args("enabled"))
			}
		}
		for _, p := range append(f.args("write"), f.args("exclude")...) {
			if p != testSettingsPath {
				t.Fatalf("本体の根の settings.local.json でない所: %v", f.calls)
			}
		}
		for _, d := range append(f.args("scratch"), f.args("fresh")...) {
			if d != filepath.Join(testRoot, ".git") {
				t.Fatalf("ロックを本体の .git の外に置いた: %v", d)
			}
		}
		firstTouch := slices.IndexFunc(kinds, func(k string) bool { return k == "install" || k == "write" })
		if firstTouch >= 0 && (!slices.Contains(kinds, "exclude") || slices.Index(kinds, "exclude") > firstTouch) {
			t.Fatalf("コミットから外す前に入れた・書いた: %v", kinds)
		}
		if c.tracked && firstTouch >= 0 {
			t.Fatalf("追跡されているのに入れた・書いた: %v", kinds)
		}
		if conflict && len(f.args("write")) > 0 {
			t.Fatal("プラグインか許す範囲が食い違うのに書いた")
		}
		if humanOff {
			now, _ := f.files[testSettingsPath]["enabledPlugins"].(map[string]any)
			if now[testPlugin] != false || report.OK {
				t.Fatalf("人の false が残らない・成功と言った: %v %v", now, report.OK)
			}
		}
		if report.OK && (conflict || c.tracked || !f.cliWorks || !f.installed) {
			t.Fatalf("成功と言ったが効かない・食い違い: %+v", report)
		}
		if len(f.args("write")) > 0 && c.intrude && f.files[testSettingsPath]["INTRUDED"] == nil {
			t.Fatal("確かめの間にほかの書き手が足した項目を、古い中身で消した")
		}
	})
}

func TestDifferingScopeValuesBlockWithOneLineToFixPerKey(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		c := drawCase(t)
		c.tracked, c.turnOffAt, c.intrude = false, -1, false
		f := c.agent()
		report := run(f, c.project)
		fixes := 0
		for _, l := range report.Lines {
			if strings.HasPrefix(l, "直す: ") {
				fixes++
			}
		}
		want := 0
		if env, ok := c.existing["env"].(map[string]any); ok {
			for _, key := range scopeKeys {
				if now, found := env[key]; found && now != wantEnv(c.project)[key] {
					want++
				}
			}
		} else if _, has := c.existing["env"]; has {
			want = len(scopeKeys)
		}
		if fixes != want {
			t.Fatalf("直す行 %d、あるべきは %d: %v", fixes, want, report.Lines)
		}
		if want > 0 && (report.OK || len(f.args("install"))+len(f.args("write")) != 0) {
			t.Fatalf("食い違うのに入れた・書いた・成功と言った: %+v", report)
		}
	})
}

func TestEveryStepOfInstallKeepsOtherWritersItems(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		c := drawCase(t)
		c.tracked, c.turnOffAt, c.intrude = false, -1, false
		if rapid.IntRange(0, 9).Draw(t, "clean") < 7 {
			delete(c.existing, "env")
			delete(c.existing, "enabledPlugins")
			c.installed, c.cliWorks = false, true
		}
		type race struct {
			at   int
			kind string
		}
		races := rapid.SliceOfN(rapid.Custom(func(t *rapid.T) race {
			return race{rapid.IntRange(0, 7).Draw(t, "at"), rapid.SampledFrom([]string{"env", "deny", "plugin_off"}).Draw(t, "kind")}
		}), 1, 3).Draw(t, "races")
		f := c.agent()
		var applied []race
		f.race = func(n int, _ string, files map[string]map[string]any) {
			data := files[testSettingsPath]
			for _, r := range races {
				if r.at != n {
					continue
				}
				switch env, _ := data["env"].(map[string]any); {
				case r.kind == "env" && (data["env"] == nil || env != nil):
					if env == nil {
						env = map[string]any{}
						data["env"] = env
					}
					env[fmt.Sprintf("RACED_%d", n)] = "1"
					applied = append(applied, r)
				case r.kind == "deny":
					perms, ok := data["permissions"].(map[string]any)
					if data["permissions"] != nil && !ok {
						continue
					}
					deny, isList := perms["deny"].([]any)
					if perms == nil {
						perms = map[string]any{}
						data["permissions"] = perms
					} else if perms["deny"] != nil && !isList {
						continue
					}
					perms["deny"] = append(deny, fmt.Sprintf("Bash(raced-%d:*)", n))
					applied = append(applied, r)
				case r.kind == "plugin_off":
					plugins, ok := data["enabledPlugins"].(map[string]any)
					if data["enabledPlugins"] != nil && !ok {
						continue
					}
					if plugins == nil {
						plugins = map[string]any{}
						data["enabledPlugins"] = plugins
					}
					plugins[testPlugin] = false
					applied = append(applied, r)
				}
			}
		}
		run(f, c.project)
		after := f.files[testSettingsPath]
		for _, r := range applied {
			switch r.kind {
			case "env":
				if env, _ := after["env"].(map[string]any); env[fmt.Sprintf("RACED_%d", r.at)] != "1" {
					t.Fatalf("別の書き手が足した env が消えた: %v", after)
				}
			case "deny":
				perms, _ := after["permissions"].(map[string]any)
				deny, _ := perms["deny"].([]any)
				if !slices.Contains(deny, any(fmt.Sprintf("Bash(raced-%d:*)", r.at))) {
					t.Fatalf("別の書き手が足した deny が消えた: %v", after)
				}
			case "plugin_off":
				if plugins, _ := after["enabledPlugins"].(map[string]any); plugins[testPlugin] != false {
					t.Fatalf("別の書き手が false にしたプラグインが戻された: %v", after)
				}
			}
		}
	})
}

func TestWhatIsWrittenStaysWhenRunAgainAnyNumberOfTimes(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		c := drawCase(t)
		c.tracked, c.turnOffAt, c.intrude, c.installCode, c.installTakes, c.cliWorks = false, -1, false, 0, true, true
		f := c.agent()
		run(f, c.project)
		first := cloneJSON(f.files[testSettingsPath])
		run(f, c.project)
		if !reflect.DeepEqual(f.files[testSettingsPath], first) {
			t.Fatalf("2回目で中身が変わった: %v → %v", first, f.files[testSettingsPath])
		}
	})
}

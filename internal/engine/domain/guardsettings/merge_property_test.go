//declscope:core

package guardsettings

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"pgregory.net/rapid"
)

var denyPool = []string{"Read(.env)", "Edit(.env)", "Bash(git push --force *)", "Bash(git push * <main-branch>)", "Bash(git push *:<main-branch>)", "Read(~/.ssh/**)"}

func genValues(t *rapid.T) Values {
	pick := func(label string, pool ...string) Text { return NewText(rapid.SampledFrom(pool).Draw(t, label)) }
	return NewValues(pick("repo", "o/r", "me/app"), pick("project", "/w/main", "/w/wt-board"), pick("worktrees", "/w", "/w/"),
		pick("prefix", "loop-", "x"), pick("branch", "main", "develop"), pick("ui", "", `^src/.*\.tsx$`), pick("principles", "", "/w/main/.claude/ui.md"),
		rapid.Bool().Draw(t, "merge"), rapid.Bool().Draw(t, "issues"))
}

func genWanted(t *rapid.T) Wanted {
	template := rapid.SliceOfN(rapid.SampledFrom(denyPool), 1, 5).Draw(t, "deny")
	return genValues(t).Wanted("skills-market", template)
}

var oddValues = []any{false, "true", float64(1), nil, "1", []any{}, map[string]any{"x": "1"}}

func genSection(t *rapid.T, name string, wanted map[string]any) (any, bool) {
	switch rapid.IntRange(0, 9).Draw(t, name+"-kind") {
	case 0, 1:
		return nil, false
	case 2:
		return nil, true
	case 3:
		return rapid.SampledFrom([]any{"text", float64(3), []any{"a"}, true}).Draw(t, name+"-odd"), true
	}
	section := map[string]any{"UNRELATED": "keep"}
	for key, value := range wanted {
		switch rapid.IntRange(0, 3).Draw(t, name+key+"-have") {
		case 0:
			section[key] = value
		case 1:
			section[key] = rapid.SampledFrom(oddValues).Draw(t, name+key+"-odd")
		}
	}
	return section, true
}

func genExisting(t *rapid.T, w Wanted) map[string]any {
	existing := map[string]any{"other": map[string]any{"deep": []any{"a"}}}
	plugins, ok := genSection(t, "plugins", map[string]any{w.plugin: true})
	if ok {
		existing["enabledPlugins"] = plugins
	}
	env := map[string]any{}
	for _, e := range w.env {
		env[e.key] = e.value
	}
	if section, ok := genSection(t, "env", env); ok {
		existing["env"] = section
	}
	switch rapid.IntRange(0, 5).Draw(t, "perm-kind") {
	case 0:
	case 1:
		existing["permissions"] = nil
	case 2:
		existing["permissions"] = map[string]any{"deny": "Read(.env)"}
	default:
		deny := []any{"keep-me"}
		for _, item := range w.deny {
			if rapid.Bool().Draw(t, "has-"+item) {
				deny = append(deny, item)
			}
		}
		existing["permissions"] = map[string]any{"allow": []any{"Bash(python3 -)"}, "deny": deny}
	}
	return existing
}

func sectionOf(existing map[string]any, name string) any {
	if v, ok := existing[name]; ok {
		return v
	}
	return map[string]any{}
}

// WHY: Merge を使って正しい扱いを決めると、Merge の誤りが期待の側にも入り、見逃す
func expectedClasses(existing map[string]any, w Wanted) map[string]string {
	out := map[string]string{}
	classify := func(name string, pairs map[string]any) {
		section, isMap := sectionOf(existing, name).(map[string]any)
		for key, value := range pairs {
			label := name + "." + key
			now, has := section[key]
			switch {
			case !isMap:
				out[label] = "conflict"
			case !has:
				out[label] = "added"
			case reflect.DeepEqual(now, value):
				out[label] = "same"
			default:
				out[label] = "conflict"
			}
		}
	}
	classify("enabledPlugins", map[string]any{w.plugin: true})
	env := map[string]any{}
	for _, e := range w.env {
		env[e.key] = e.value
	}
	classify("env", env)
	var deny []any
	listed := true
	switch p := sectionOf(existing, "permissions").(type) {
	case map[string]any:
		if d, ok := p["deny"]; ok {
			deny, listed = d.([]any)
		}
	default:
		listed = false
	}
	for _, item := range w.deny {
		label := "permissions.deny: " + item
		switch {
		case !listed:
			out[label] = "conflict"
		case slices.Contains(deny, any(item)):
			out[label] = "same"
		default:
			out[label] = "added"
		}
	}
	return out
}

func actualClasses(m Merged) (map[string]string, bool) {
	out := map[string]string{}
	twice := false
	for kind, labels := range map[string][]string{"added": m.added, "same": m.same, "conflict": m.conflicts} {
		for _, label := range labels {
			name, _, _ := strings.Cut(label, "（")
			if _, dup := out[name]; dup {
				twice = true
			}
			out[name] = kind
		}
	}
	return out, twice
}

func TestMergeCountsEachItemOnceInItsRightKind(t *testing.T) {
	w := NewValues(NewText("o/r"), NewText("/w/main"), NewText("/w"), NewText("loop-"), NewText("main"), NewText(""), NewText(""), true, false).
		Wanted("skills-market", []string{"Read(.env)"})
	for _, odd := range []any{"true", float64(1)} {
		existing := map[string]any{"enabledPlugins": map[string]any{w.plugin: odd}}
		got, twice := actualClasses(Merge(existing, w))
		if want := expectedClasses(existing, w); twice || !reflect.DeepEqual(got, want) || want["enabledPlugins."+w.plugin] != "conflict" {
			t.Fatalf("型だけ違う値 %#v の扱いが違う: 二重=%v 実際=%v 見本=%v", odd, twice, got, want)
		}
	}
	rapid.Check(t, func(t *rapid.T) {
		w := genWanted(t)
		existing := genExisting(t, w)
		got, twice := actualClasses(Merge(existing, w))
		if twice || !reflect.DeepEqual(got, expectedClasses(existing, w)) {
			t.Fatalf("項目の扱いが違う: 二重=%v 実際=%v 見本=%v", twice, got, expectedClasses(existing, w))
		}
	})
}

func TestMergingTwiceAddsNothingMore(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		w := genWanted(t)
		first := Merge(genExisting(t, w), w)
		if n := len(first.added) + len(first.same) + len(first.conflicts); n != 1+len(w.env)+len(w.deny) {
			t.Fatalf("項目の数え方が合わない: %d", n)
		}
		second := Merge(first.settings, w)
		if len(second.added) > 0 || !reflect.DeepEqual(second.settings, first.settings) {
			t.Fatalf("2回目にも足した: %v", second.added)
		}
	})
}

func kept(before, after any, where string) string {
	switch b := before.(type) {
	case map[string]any:
		a, ok := after.(map[string]any)
		if !ok {
			return where + " が物でなくなった"
		}
		for key, value := range b {
			got, has := a[key]
			if !has {
				return where + "." + key + " が消えた"
			}
			if why := kept(value, got, where+"."+key); why != "" {
				return why
			}
		}
		return ""
	case []any:
		a, ok := after.([]any)
		if !ok || len(a) < len(b) || !reflect.DeepEqual(a[:len(b)], b) {
			return where + " の並びが変わった"
		}
		return ""
	}
	if !reflect.DeepEqual(before, after) {
		return fmt.Sprintf("%s が %v から %v に変わった", where, before, after)
	}
	return ""
}

func TestMergeNeverRemovesOrOverwritesAndNeverChangesItsInput(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		w := genWanted(t)
		existing := genExisting(t, w)
		snapshot := clone(existing)
		m := Merge(existing, w)
		if !reflect.DeepEqual(existing, snapshot) {
			t.Fatal("渡した設定そのものを書き換えた")
		}
		if why := kept(existing, m.settings, "設定"); why != "" {
			t.Fatal(why)
		}
		plugins, _ := m.settings["enabledPlugins"].(map[string]any)
		if slices.Contains(m.added, "enabledPlugins."+w.plugin) && plugins[w.plugin] != true {
			t.Fatal("プラグインを足したと数えたのに真でない")
		}
		conflictOnPlugin := slices.ContainsFunc(m.conflicts, func(c string) bool { return strings.HasPrefix(c, "enabledPlugins."+w.plugin) })
		if conflictOnPlugin != (m.pluginConflict != "") {
			t.Fatal("プラグインの食い違いと pluginConflict が合わない")
		}
	})
}

func TestDifferingScopeValuesAlwaysBlockWithLinesToFix(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		w := genWanted(t)
		existing := genExisting(t, w)
		env, isMap := sectionOf(existing, "env").(map[string]any)
		want := 0
		for _, e := range w.env {
			if !scopeKey(e.key) {
				continue
			}
			if now, has := env[e.key]; !isMap || (has && !reflect.DeepEqual(now, e.value)) {
				want++
			}
		}
		blockers := Merge(existing, w).Blockers()
		lines := 0
		for _, b := range blockers {
			if strings.HasPrefix(b, "直す: ") {
				lines++
			}
		}
		if lines != want {
			t.Fatalf("直す行が %d、あるべきは %d: %v", lines, want, blockers)
		}
	})
}

func TestEnvVarsAndDenyAreBuiltOnlyFromTheValues(t *testing.T) {
	v := NewValues(NewText("o/r"), NewText("/w/main"), NewText("/w/"), NewText("loop-"), NewText("main"), NewText(""), NewText(""), false, true)
	w := v.Wanted("m", []string{"Bash(git push * <main-branch>)", "Bash(git push * <main-branch>)", "Read(.env)"})
	want := []envVar{{"LOOP_ALLOWED_DIRS", "/w/loop-*:/w/main"}, {"LOOP_REPO", "o/r"}, {"LOOP_ALLOW_MERGE", "0"}, {"LOOP_ALLOW_ISSUES", "1"}}
	if !reflect.DeepEqual(w.env, want) {
		t.Fatalf("env %v", w.env)
	}
	if !reflect.DeepEqual(w.deny, []string{"Bash(git push * main)", "Read(.env)"}) || w.plugin != "improvement-loop-guards@m" {
		t.Fatalf("deny・鍵 %v %q", w.deny, w.plugin)
	}
	withUI := NewValues(NewText("o/r"), NewText("/p"), NewText("/w"), NewText("x"), NewText("main"), NewText("re"), NewText("/p/ui.md"), true, true)
	if got := withUI.env(); len(got) != 6 || got[4].key != "LOOP_UI_PATHS_REGEX" || got[5].value != "/p/ui.md" {
		t.Fatalf("画面の型・原則の写しは値があるときだけ書く: %v", got)
	}
}

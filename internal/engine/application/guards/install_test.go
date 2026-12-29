//declscope:core

package guards

import (
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/guardsettings"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

const (
	testRoot   = "/repo/main"
	testPlugin = "improvement-loop-guards@improvement-loop-skills"
)

var testSettingsPath = filepath.Join(testRoot, settingsLocal)

func text(s string) guardsettings.Text { return guardsettings.NewText(s) }

func values(project string) guardsettings.Values {
	return guardsettings.NewValues(text("o/r"), text(project), text("/wt"), text("loop-"), text("main"), text(""), text(""), false, false)
}

func run(f *fakeAgent, project string) Report {
	return NewInstaller(f).Run(values(project))
}

func wantEnv(project string) map[string]any {
	return map[string]any{"LOOP_ALLOWED_DIRS": "/wt/loop-*:" + project, "LOOP_REPO": "o/r", "LOOP_ALLOW_MERGE": "0", "LOOP_ALLOW_ISSUES": "0"}
}

func TestAWorktreeProjectWritesToTheMainRootAndInstallsThere(t *testing.T) {
	f := newFake()
	f.installed = false
	f.roots["/wt/loop-a"] = testRoot
	report := run(f, "/wt/loop-a")
	if !report.OK || report.Path != testSettingsPath {
		t.Fatalf("%+v", report)
	}
	if !reflect.DeepEqual(f.args("install"), []string{testRoot}) {
		t.Fatalf("入れた場所 %v", f.args("install"))
	}
	for _, cwd := range f.args("enabled") {
		if cwd != "/wt/loop-a" {
			t.Fatalf("効くかを project-dir で確かめていない: %v", f.args("enabled"))
		}
	}
	got := f.files[testSettingsPath]
	if !reflect.DeepEqual(got["env"], wantEnv("/wt/loop-a")) || got["enabledPlugins"].(map[string]any)[testPlugin] != true {
		t.Fatalf("設定 %v", got)
	}
	template := guardsettings.DenyTemplate()
	deny := make([]any, len(template))
	for i, rule := range template {
		deny[i] = strings.ReplaceAll(rule, "<main-branch>", "main")
	}
	if !reflect.DeepEqual(got["permissions"], map[string]any{"deny": deny}) || !slices.Contains(deny, any("Bash(git push * main)")) {
		t.Fatalf("deny %v（%v のはず）", got["permissions"], deny)
	}
}

func TestASecondRunChangesNothingAndDoesNotInstallAgain(t *testing.T) {
	f := newFake()
	f.installed = false
	run(f, testRoot)
	first := cloneJSON(f.files[testSettingsPath])
	second := run(f, testRoot)
	if !second.OK || !reflect.DeepEqual(f.files[testSettingsPath], first) || len(f.args("install")) != 1 {
		t.Fatalf("2回目 %+v 入れた回数 %d", second, len(f.args("install")))
	}
	for _, line := range second.Lines {
		if strings.HasPrefix(line, "足した") {
			t.Fatalf("2回目に足した: %v", second.Lines)
		}
	}
}

func TestExistingItemsStayAndADifferingValueIsReportedNotOverwritten(t *testing.T) {
	f := newFake()
	f.files[testSettingsPath] = map[string]any{"permissions": map[string]any{"allow": []any{"Bash(python3 -)"}}, "env": map[string]any{"LOOP_REPO": "someone/else", "KEEP": "1"}}
	f.installed = false
	report := run(f, testRoot)
	if report.OK {
		t.Fatalf("許す範囲が違うのに成功と言った: %v", report.Lines)
	}
	if !reflect.DeepEqual(f.files[testSettingsPath]["env"], map[string]any{"LOOP_REPO": "someone/else", "KEEP": "1"}) || len(f.args("install")) != 0 {
		t.Fatalf("書いた・入れた %v", f.files[testSettingsPath])
	}
	if want := "直す: env.LOOP_REPO を \"o/r\" にする（今は \"someone/else\"。広い・違う範囲のまま回さない）"; !slices.Contains(report.Lines, want) {
		t.Fatalf("直す行 %v", report.Lines)
	}
}

func TestAPluginTurnedOffByHandIsNotInstalledAndFails(t *testing.T) {
	f := newFake()
	f.installed = false
	f.files[testSettingsPath] = map[string]any{"enabledPlugins": map[string]any{testPlugin: false}}
	report := run(f, testRoot)
	if report.OK || len(f.args("install")) != 0 || !reflect.DeepEqual(f.files[testSettingsPath], map[string]any{"enabledPlugins": map[string]any{testPlugin: false}}) {
		t.Fatalf("人の false を戻した・成功と言った %+v", report)
	}
	for _, line := range report.Lines {
		if strings.HasPrefix(line, "足した") {
			t.Fatalf("書いていない項目を足したと出した: %v", report.Lines)
		}
	}
	if !slices.ContainsFunc(report.Lines, func(l string) bool { return strings.HasPrefix(l, "書かなかった: env.LOOP_REPO") }) {
		t.Fatalf("書かなかった行が無い: %v", report.Lines)
	}
}

func TestATrackedSettingsFileIsLeftAloneAndFails(t *testing.T) {
	f := newFake()
	f.tracked = true
	f.installed = false
	f.files[testSettingsPath] = map[string]any{"env": map[string]any{"KEEP": "1"}}
	report := run(f, testRoot)
	if report.OK || len(f.args("install")) != 0 || len(f.args("write")) != 0 || !strings.Contains(strings.Join(report.Lines, "\n"), "追跡") {
		t.Fatalf("%+v", report)
	}
}

func TestUnreadableSettingsAndUnknownMainRootStopBeforeAnything(t *testing.T) {
	f := newFake()
	f.unreadable[testSettingsPath] = "同じ鍵が2回ある: env"
	report := run(f, testRoot)
	if report.OK || len(f.args("install"))+len(f.args("write"))+len(f.args("exclude")) != 0 || !strings.Contains(report.Lines[0], "同じ鍵が2回ある") {
		t.Fatalf("%+v", report)
	}
	g := newFake()
	g.roots["/nogit"] = ""
	if r := run(g, "/nogit"); r.OK || !strings.Contains(r.Lines[0], "本体のチェックアウトを求められない") || len(g.calls) != 1 {
		t.Fatalf("%+v %v", r, g.calls)
	}
}

func TestAWideAllowedDirsFromAnEarlierVersionFailsWithALineToFix(t *testing.T) {
	f := newFake()
	f.files[testSettingsPath] = map[string]any{"env": map[string]any{"LOOP_ALLOWED_DIRS": "/*:/p"}}
	report := run(f, testRoot)
	want := "直す: env.LOOP_ALLOWED_DIRS を \"/wt/loop-*:/repo/main\" にする（今は \"/*:/p\"。広い・違う範囲のまま回さない）"
	if report.OK || !slices.Contains(report.Lines, want) || len(f.args("install")) != 0 {
		t.Fatalf("%+v", report)
	}
	if !reflect.DeepEqual(f.files[testSettingsPath], map[string]any{"env": map[string]any{"LOOP_ALLOWED_DIRS": "/*:/p"}}) {
		t.Fatalf("書き換えた %v", f.files[testSettingsPath])
	}
}

func TestAMissingCliAndAFailedInstallFailInsteadOfPassingSilently(t *testing.T) {
	f := newFake()
	f.installed, f.installCode = false, -1
	r := run(f, testRoot)
	if r.OK || !strings.Contains(strings.Join(r.Lines, "\n"), "入れられない（終了コード -1）") || len(f.args("write")) != 0 {
		t.Fatalf("%+v", r)
	}
	g := newFake()
	g.installed, g.installTakes = false, false
	if r := run(g, testRoot); r.OK || !strings.Contains(strings.Join(r.Lines, "\n"), "効くと確かめられない") {
		t.Fatalf("入れたと答えて効かないのに成功: %+v", r)
	}
	h := newFake()
	h.cliWorks = false
	if r := run(h, testRoot); r.OK {
		t.Fatalf("CLI を呼べないのに成功: %+v", r)
	}
}

func TestBadValuesWriteNothingAndCallNothing(t *testing.T) {
	bad := []struct {
		name string
		v    guardsettings.Values
		want string
	}{
		{"missing worktrees", guardsettings.NewValues(text("o/r"), text("/p"), text(""), text("loop-"), text("main"), text(""), text(""), true, false), "worktrees-dir"},
		{"wildcard prefix", guardsettings.NewValues(text("o/r"), text("/p"), text("/w"), text("*"), text("main"), text(""), text(""), false, false), "worktree-prefix"},
		{"not text", guardsettings.NewValues(text("o/r"), text("/p"), text("/w"), guardsettings.NotText("false"), text("main"), text(""), text(""), false, false), "worktree-prefix は文字列にする"},
	}
	for _, c := range bad {
		f := newFake()
		r := NewInstaller(f).Run(c.v)
		if r.OK || len(f.calls) != 0 || !strings.Contains(strings.Join(r.Lines, "\n"), c.want) {
			t.Errorf("%s: %+v %v", c.name, r, f.calls)
		}
	}
}

func TestTheReportLinesAreInTheLanguageOfTheLoop(t *testing.T) {
	f := newFake()
	f.installed, f.installCode = false, 1
	r := NewInstaller(f).Run(values(testRoot).In(message.English))
	want := "Cannot install plugin " + testPlugin + " (exit code 1): cannot install (fake)"
	if r.OK || !slices.Equal(r.Lines, []string{want}) {
		t.Fatalf("%+v", r)
	}
	bad := guardsettings.NewValues(text("o/r"), text("/p"), text(""), text("loop-"), text("main"), text(""), text(""), false, false)
	english := NewInstaller(newFake()).Run(bad.In(message.English)).Lines
	if len(english) != 1 || !strings.HasPrefix(english[0], "Fix the value in config.yaml (nothing was written): worktrees-dir is empty") {
		t.Fatalf("%v", english)
	}
}

func TestAPluginTurnedOffJustBeforeTheWriteStopsTheWriteToo(t *testing.T) {
	f := newFake()
	f.installed = false
	f.race = func(_ int, kind string, files map[string]map[string]any) {
		if kind == "scratch" {
			files[testSettingsPath]["enabledPlugins"] = map[string]any{testPlugin: false}
		}
	}
	report := run(f, testRoot)
	if report.OK || len(f.args("write")) != 0 {
		t.Fatalf("人が切ったのに書いた・成功と言った: %+v %v", report, f.calls)
	}
	if env := f.files[testSettingsPath]["env"]; env != nil {
		t.Fatalf("足す項目を書いた: %v", env)
	}
}

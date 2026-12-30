//declscope:core

package guard

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/guardsettings"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

const plugin = "improvement-loop-guards@improvement-loop-skills"

const fakeClaude = `#!/bin/sh
echo "$1 $2 $PWD" >> "$FAKE_LOG"
if [ "$1 $2" = "plugin list" ]; then
  if [ -f "$FAKE_MARKER" ] && grep -q '"` + plugin + `": true' "$FAKE_SETTINGS" 2>/dev/null; then
    echo '[{"id": "` + plugin + `", "enabled": true}]'
  else
    echo '[{"id": "` + plugin + `", "enabled": false}]'
  fi
elif [ "$1 $2" = "plugin install" ]; then
  mkdir -p .claude
  printf '{"enabledPlugins": {"` + plugin + `": true}}' > .claude/settings.local.json
  : > "$FAKE_MARKER"
fi
`

type env struct {
	main, worktree, settings, log, config string
}

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v %s", args, err, out)
	}
}

func setup(t *testing.T, configExtra string) env {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git が無い")
	}
	for k, v := range map[string]string{"GIT_CONFIG_GLOBAL": os.DevNull, "GIT_CONFIG_NOSYSTEM": "1", "GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@example.invalid",
		"GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@example.invalid", "HOME": t.TempDir(), "XDG_CONFIG_HOME": t.TempDir()} {
		t.Setenv(k, v)
	}
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	e := env{main: filepath.Join(base, "project"), worktree: filepath.Join(base, "wt-board"), log: filepath.Join(base, "calls.log"), config: filepath.Join(base, "config.yaml")}
	e.settings = filepath.Join(e.main, ".claude", "settings.local.json")
	if err := os.MkdirAll(e.main, 0o755); err != nil {
		t.Fatal(err)
	}
	git(t, e.main, "init", "-q", "-b", "main")
	git(t, e.main, "commit", "-q", "--allow-empty", "-m", "init")
	git(t, e.main, "worktree", "add", "-q", "--detach", e.worktree)
	bin := filepath.Join(base, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "claude"), []byte(fakeClaude), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FAKE_LOG", e.log)
	t.Setenv("FAKE_MARKER", filepath.Join(base, "installed"))
	t.Setenv("FAKE_SETTINGS", e.settings)
	yaml := "repo: o/r\nproject-dir: " + e.worktree + "\nworktrees-dir: " + base + "\nworktree-prefix: loop-\nmain-branch: trunk\nauto-merge: false\ndiscussion-issues: true\n" + configExtra
	if err := os.WriteFile(e.config, []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	return e
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func refusedLines(t *testing.T, err error) []string {
	t.Helper()
	var r refusal
	if !errors.As(err, &r) {
		t.Fatalf("断りの誤りでない: %v", err)
	}
	return r.lines
}

func hasLine(lines []string, part string) bool {
	return slices.ContainsFunc(lines, func(l string) bool { return strings.Contains(l, part) })
}

func (e env) calls(t *testing.T, kind string) []string {
	t.Helper()
	body, err := os.ReadFile(e.log)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	var out []string
	for _, l := range strings.Split(strings.TrimSpace(string(body)), "\n") {
		if strings.HasPrefix(l, kind+" ") {
			out = append(out, strings.TrimPrefix(l, kind+" "))
		}
	}
	return out
}

func (e env) read(t *testing.T) map[string]any {
	t.Helper()
	var data map[string]any
	if err := json.Unmarshal([]byte(readFile(t, e.settings)), &data); err != nil {
		t.Fatal(err)
	}
	return data
}

func TestInstallFromAWorktreeWritesTheMainCheckoutOnceAndIsIdempotent(t *testing.T) {
	e := setup(t, "")
	if err := NewGuard(e.config).Install(context.Background()); err != nil {
		t.Fatal(err)
	}
	if installs := e.calls(t, "plugin install"); len(installs) != 1 || installs[0] != e.main {
		t.Fatalf("入れた場所 %v", installs)
	}
	if _, err := os.Stat(filepath.Join(e.worktree, ".claude")); err == nil {
		t.Fatal("worktree の側に設定を書いた")
	}
	data := e.read(t)
	env := data["env"].(map[string]any)
	if env["LOOP_ALLOWED_DIRS"] != filepath.Dir(e.main)+"/loop-*:"+e.worktree || env["LOOP_ALLOW_MERGE"] != "0" || env["LOOP_ALLOW_ISSUES"] != "1" {
		t.Fatalf("env %v", env)
	}
	if _, has := env["LOOP_UI_PATHS_REGEX"]; has {
		t.Fatal("設定に値が無いのにフックの既定を上書きした")
	}
	before := readFile(t, e.settings)
	if err := NewGuard(e.config).Install(context.Background()); err != nil {
		t.Fatal(err)
	}
	after := readFile(t, e.settings)
	if before != after || len(e.calls(t, "plugin install")) != 1 {
		t.Fatal("2回目に書いた・入れた")
	}
	exclude := readFile(t, filepath.Join(e.main, ".git", "info", "exclude"))
	if strings.Count(exclude, "/.claude/settings.local.json") != 1 {
		t.Fatalf("除外 %q", exclude)
	}
	deny := data["permissions"].(map[string]any)["deny"].([]any)
	filled := func(got any, rule string) bool { return got == strings.ReplaceAll(rule, "<main-branch>", "trunk") }
	if !slices.EqualFunc(deny, guardsettings.DenyTemplate(), filled) {
		t.Fatalf("設定の main-branch で埋めた禁止の一覧でない: %v", deny)
	}
}

func TestNonTextAndMissingConfigValuesAreRefusedWithoutCallingAnything(t *testing.T) {
	e := setup(t, "")
	body := "repo: o/r\nproject-dir: /p\nworktree-prefix: false\nmain-branch: main\n"
	if err := os.WriteFile(e.config, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if lines := refusedLines(t, NewGuard(e.config).Install(context.Background())); !hasLine(lines, "worktree-prefix は文字列にする: false") {
		t.Fatalf("%v", lines)
	}
	if _, statErr := os.Stat(e.log); statErr == nil {
		t.Fatal("値が不正なのに CLI を呼んだ")
	}
	if err := NewGuard(filepath.Join(filepath.Dir(e.config), "none.yaml")).Install(context.Background()); err == nil {
		t.Fatal("設定が無いのに通った")
	}
}

func TestAPluginTurnedOffByHandIsNotInstalledAndTheRefusalNamesTheFix(t *testing.T) {
	e := setup(t, "")
	if err := os.MkdirAll(filepath.Dir(e.settings), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(e.settings, []byte(`{"enabledPlugins": {"`+plugin+`": false}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if lines := refusedLines(t, NewGuard(e.config).Install(context.Background())); !hasLine(lines, "プラグインを入れない") || len(e.calls(t, "plugin install")) != 0 {
		t.Fatalf("%v", lines)
	}
	if e.read(t)["enabledPlugins"].(map[string]any)[plugin] != false {
		t.Fatal("人の false を戻した")
	}
}

func TestAnEnglishLoopIsRefusedInEnglish(t *testing.T) {
	e := setup(t, "language: en\n")
	if err := os.MkdirAll(filepath.Dir(e.settings), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(e.settings, []byte(`{"enabledPlugins": {"`+plugin+`": false}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	err := NewGuard(e.config).Install(context.Background())
	if lines := refusedLines(t, err); !hasLine(lines, "Not installing the plugin: ") {
		t.Fatalf("%v", lines)
	}
	englishStarts(t, message.FromError(err), "Cannot install the guards (fix this, then resume)\n")
	missing := NewGuard(filepath.Join(filepath.Dir(e.config), "none.yaml")).Install(context.Background())
	englishStarts(t, message.FromError(missing), "Cannot read the settings: ")
}

func englishStarts(t *testing.T, text message.Text, want string) {
	t.Helper()
	if en := text.In(message.English); !strings.HasPrefix(en, want) {
		t.Errorf("%q（期待の頭 %q）", en, want)
	}
}

func TestAMissingCliFailsInsteadOfPassingSilently(t *testing.T) {
	e := setup(t, "")
	t.Setenv("PATH", "/usr/bin:/bin")
	if lines := refusedLines(t, NewGuard(e.config).Install(context.Background())); !hasLine(lines, "入れられない") {
		t.Fatalf("%v", lines)
	}
}

func TestEveryEnvKeyWrittenIsDocumentedInTheExample(t *testing.T) {
	var example struct {
		Env map[string]string `json:"env"`
	}
	body, err := os.ReadFile("../../../../plugins/improvement-loop-guards/hooks/settings.example.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(body, &example); err != nil {
		t.Fatal(err)
	}
	e := setup(t, "ui-paths-regex: re\nui-principles-file: /p/ui.md\n")
	raw, err := readConfig(e.config)
	if err != nil {
		t.Fatal(err)
	}
	v := valuesOf(raw)
	written := guardsettings.Merge(map[string]any{}, v.Wanted("m", nil)).Settings()["env"].(map[string]any)
	if len(written) != 6 {
		t.Errorf("値のある6つが書かれていない: %v", written)
	}
	for key := range written {
		if _, ok := example.Env[key]; !ok {
			t.Errorf("env.%s が settings.example.json に無い", key)
		}
	}
}

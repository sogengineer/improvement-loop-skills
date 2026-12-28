//declscope:core

package boardcli

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/board/infrastructure/distbuild"
)

func builtFrom(t *testing.T, root, cache string) string {
	t.Helper()
	source := filepath.Join(root, "skills", "improvement-loop", "board")
	for _, name := range []string{"Dockerfile", ".dockerignore", "index.html", "package.json", "pnpm-lock.yaml", "pnpm-workspace.yaml",
		"tsconfig.json", "vite.config.ts", "scripts/emit-licenses.ts", "src/main.ts"} {
		path := filepath.Join(source, filepath.FromSlash(name))
		if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o700), os.WriteFile(path, []byte(root+name), 0o600)); err != nil {
			t.Fatal(err)
		}
	}
	built, err := distbuild.Screen(source, filepath.Join(cache, "improvement-loop", "board"), func(_, to string) error {
		return errors.Join(os.MkdirAll(to, 0o700), os.WriteFile(filepath.Join(to, "index.html"), []byte("x"), 0o600))
	})
	if err != nil {
		t.Fatal(err)
	}
	return built
}

func printed(t *testing.T, code int, args ...string) string {
	t.Helper()
	var out, log bytes.Buffer
	if got := Main(args, nil, &out, &log); got != code {
		t.Fatalf("%v: 終了コード %d（%d のはず） %s", args, got, code, log.String())
	}
	return out.String()
}

func TestScreenPrintsOnlyTheFolderOfTheBuiltScreen(t *testing.T) {
	root, cache := t.TempDir(), t.TempDir()
	t.Setenv("LOOP_SKILLS_ROOT", root)
	t.Setenv("XDG_CACHE_HOME", cache)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	built := builtFrom(t, root, cache)
	if out := printed(t, exitOK, "--screen"); out != built+"\n" {
		t.Fatalf("標準出力 %q（%q のはず）", out, built+"\n")
	}
	for _, args := range [][]string{{"--screen", "--print"}, {"--screen", "--port", "1"}, {"--screen", "x"}} {
		if out := printed(t, exitUsage, args...); out != "" {
			t.Errorf("%v: 標準出力 %q", args, out)
		}
	}
}

func TestScreenComesFromTheInstalledPluginUnlessAFolderIsGiven(t *testing.T) {
	home, claude, given, cache := t.TempDir(), t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", cache)
	installed := filepath.Join("plugins", "marketplaces", "improvement-loop-skills")
	for _, c := range []struct{ claude, given, from string }{
		{from: filepath.Join(home, ".claude", installed)},
		{claude: claude, from: filepath.Join(claude, installed)},
		{claude: claude, given: given, from: given},
	} {
		t.Setenv("CLAUDE_CONFIG_DIR", c.claude)
		t.Setenv("LOOP_SKILLS_ROOT", c.given)
		built := builtFrom(t, c.from, cache)
		if out := printed(t, exitOK, "--screen"); out != built+"\n" {
			t.Errorf("%+v: 標準出力 %q（%q のはず）", c, out, built+"\n")
		}
	}
}

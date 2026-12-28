//declscope:core

// WHY: 出力が変わった理由を確かめずに PARITY_UPDATE=1 で見本を書き直すと、意図しない変化が通る
package checkplan

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var (
	updateGolden = os.Getenv("PARITY_UPDATE") != ""
	mergeBaseID  = regexp.MustCompile(`merge-base=[0-9a-f]+`)
)

type world struct {
	repo  string
	cache string
	env   []string
}

func writeFile(t *testing.T, root, rel, text string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func gitIn(t *testing.T, dir string, env []string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir, cmd.Env = dir, env
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

var baseFiles = map[string]string{
	"README.md":                                                "# readme\n",
	"go.mod":                                                   "module x\n",
	"cmd/loopctl/main.go":                                      "package main\n",
	"internal/a/a.go":                                          "package a\n",
	"internal/devtools/checkplan/x.go":                         "package x\n",
	"internal/devtools/tlacheck/y.go":                          "package y\n",
	"internal/runner/spec/Runner.tla":                          "---- MODULE Runner ----\n====\n",
	"internal/runner/spec/Runner.cfg":                          "SPECIFICATION Spec\n",
	"tools/tla/Dockerfile":                                     "FROM x\n",
	"tests/test_x.py":                                          "x = 1\n",
	"skills/improvement-loop/board/src/a.ts":                   "export const a = 1\n",
	"skills/improvement-loop/board/test/domain/a.test.ts":      "a\n",
	"skills/improvement-loop/board/test/fixtures/x.board.json": "{\"core_version\": \"1\", \"rows\": [1]}\n",
	"skills/improvement-loop/board/test/fixtures/y.json":       "{}\n",
	"skills/improvement-loop/board/package.json":               "{}\n",
	"skills/improvement-loop/board/Dockerfile":                 "FROM y\n",
	"skills/improvement-loop/loopctl/a.py":                     "a = 1\n",
	"skills/improvement-loop/AGENTS.md":                        "agents\n",
}

func newWorld(t *testing.T, table string) *world {
	t.Helper()
	repo, cache := t.TempDir(), t.TempDir()
	chrome := filepath.Join(t.TempDir(), "chrome")
	if err := os.WriteFile(chrome, []byte("#!/bin/sh\necho 'Fake Chrome 1.0'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	env := append(os.Environ(), "XDG_CACHE_HOME="+cache, "HOME="+cache, "CHROME_BIN="+chrome, "PYTHONDONTWRITEBYTECODE=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com",
		"GIT_AUTHOR_DATE=2026-01-01T00:00:00+0000", "GIT_COMMITTER_DATE=2026-01-01T00:00:00+0000")
	w := &world{repo: repo, cache: cache, env: env}
	for rel, text := range baseFiles {
		writeFile(t, repo, rel, text)
	}
	writeFile(t, repo, "tools/check-plan.json", table)
	writeFile(t, repo, "tools/flaky-quarantine.json", "{\n  \"limits\": {\"max_entries\": 5, \"max_days\": 14},\n  \"entries\": []\n}\n")
	gitIn(t, repo, env, "init", "-q", "-b", "main")
	gitIn(t, repo, env, "add", "-A")
	gitIn(t, repo, env, "commit", "-q", "-m", "base")
	writeFile(t, cache, "improvement-loop/check-plan/chrome-version", "Fake Chrome 1.0\n")
	return w
}

func (w *world) runGo(t *testing.T, args ...string) string {
	t.Helper()
	for _, kv := range w.env {
		if k, v, ok := strings.Cut(kv, "="); ok && (strings.HasPrefix(k, "XDG_") || k == "HOME" || k == "CHROME_BIN") {
			t.Setenv(k, v)
		}
	}
	var out, errs bytes.Buffer
	code := Main(append(args, "--root", w.repo), &out, &errs)
	return mergeBaseID.ReplaceAllString(fmt.Sprintf("%s%s[exit %d]\n", out.String(), errs.String(), code), "merge-base=<id>")
}

func golden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", "golden", name+".txt")
	if updateGolden {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("見本 %s が無い（PARITY_UPDATE=1 で Python の出力から作る）: %v", path, err)
	}
	if string(want) != got {
		t.Fatalf("%s が見本と違う\n--- 見本\n%s\n--- 今\n%s", name, want, got)
	}
}

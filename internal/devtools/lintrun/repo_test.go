//declscope:core

package lintrun

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func write(t *testing.T, root, rel, text string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func repo(t *testing.T) (string, *bytes.Buffer) {
	t.Helper()
	root := t.TempDir()
	for rel, text := range map[string]string{
		"go.mod": "module a\n", "tools/gorules/go.mod": "module b\n", "tools/gorules/testdata/x/go.mod": "module c\n",
		"samples/one/hit/a.go": "package a\n", "samples/one/hit/sub/b.go": "package b\n", "samples/one/miss/c.go": "package c\n", "samples/two/hit/d.go": "package d\n",
	} {
		write(t, root, rel, text)
	}
	cmd := exec.Command("git", "init", "-q")
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	return root, &bytes.Buffer{}
}

func TestModulesListGoModFoldersWithoutTestdata(t *testing.T) {
	root, out := repo(t)
	got, err := host{root: root, out: out, errs: out}.modules()
	if err != nil || !slices.Equal(got, []string{"", "tools/gorules"}) {
		t.Fatalf("%v %v", got, err)
	}
}

func TestSamplesAndGoFiles(t *testing.T) {
	root, out := repo(t)
	r := host{root: root, out: out, errs: out}
	if names, err := r.samples("samples"); err != nil || !slices.Equal(names, []string{"one", "two"}) {
		t.Fatalf("%v %v", names, err)
	}
	if files, err := r.goFiles("samples/one/hit"); err != nil || !slices.Equal(files, []string{"a.go", "sub/b.go"}) {
		t.Fatalf("%v %v", files, err)
	}
}

func TestSampleCopiesToATemporaryFolderAndReportsRelativePaths(t *testing.T) {
	root, out := repo(t)
	script := filepath.Join(root, "linter")
	write(t, root, "linter", "#!/bin/sh\necho \"$(pwd)/a.go:1:1: bad ($GOOS)\"\necho \"cfg=$(cat \"$2\")\"\necho oops >&2\n")
	if err := os.Chmod(script, 0o755); err != nil {
		t.Fatal(err)
	}
	r := host{root: root, out: out, errs: out}
	stdout, stderr := r.sample(script, []string{"run", "{config}"}, "samples/one/hit", "CONFIG-TEXT", "linux")
	if !strings.HasPrefix(stdout, "a.go:1:1: bad (linux)") || !strings.Contains(stdout, "cfg=CONFIG-TEXT") || strings.TrimSpace(stderr) != "oops" {
		t.Fatalf("%q %q", stdout, stderr)
	}
	if _, err := os.Stat(filepath.Join(root, "samples/one/hit/config.yml")); err == nil {
		t.Fatal("見本の中に設定を書いた")
	}
}

func TestRunStartsTheBinaryInTheModuleWithTheGOOSAndTheAbsoluteConfig(t *testing.T) {
	root, out := repo(t)
	script := filepath.Join(root, "linter")
	write(t, root, "linter", "#!/bin/sh\necho \"$GOOS $(basename \"$(pwd)\") $2\"\nexit 3\n")
	if err := os.Chmod(script, 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, root, ".cfg.yml", "x")
	code := host{root: root, out: out, errs: out}.run(script, []string{"run", "{config}"}, ".cfg.yml", "tools/gorules", "windows")
	if code != 3 || !strings.Contains(out.String(), "windows gorules "+filepath.Join(root, ".cfg.yml")) {
		t.Fatalf("%d %q", code, out.String())
	}
}

func TestRunBuildsOnlyTheAppWithPureGo(t *testing.T) {
	t.Setenv("CGO_ENABLED", "1")
	t.Setenv("GOFLAGS", "")
	root, out := repo(t)
	script := filepath.Join(root, "linter")
	write(t, root, "linter", "#!/bin/sh\necho \"cgo=$CGO_ENABLED flags=$GOFLAGS\"\n")
	if err := os.Chmod(script, 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, root, "apps/desktop/go.mod", "module d\n")
	for module, want := range map[string]string{"apps/desktop": "cgo=0 flags=-tags=purego\n", "": "cgo=1 flags=\n", "tools/gorules": "cgo=1 flags=\n"} {
		out.Reset()
		if code := (host{root: root, out: out, errs: out}).run(script, nil, ".cfg.yml", module, ""); code != 0 || out.String() != want {
			t.Fatalf("%q: %d %q", module, code, out.String())
		}
	}
}

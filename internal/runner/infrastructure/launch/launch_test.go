//go:build unix

//declscope:core

package launch

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestDetachedChildRunsInItsOwnSession(t *testing.T) {
	out := filepath.Join(t.TempDir(), "runner.out")
	if err := Detach("/bin/sh", []string{"-c", "ps -o pgid= -p $$; echo $$; echo end"}, out); err != nil {
		t.Fatal(err)
	}
	var lines []string
	for i := 0; i < 400 && !strings.Contains(strings.Join(lines, " "), "end"); i++ {
		time.Sleep(25 * time.Millisecond)
		raw, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		lines = strings.Fields(string(raw))
	}
	if len(lines) != 3 || lines[0] != lines[1] {
		t.Fatalf("起こした側の組に残っている（組の番号と自分の番号が違う）: %q", lines)
	}
}

func TestKeptFileIsOnlyForTheOwner(t *testing.T) {
	cache := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cache)
	path, err := keptPath("/l/one")
	if err != nil || filepath.Dir(path) != filepath.Join(cache, "improvement-loop", "launch") {
		t.Fatalf("控えの場所 %s %v", path, err)
	}
	if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, nil, 0o644)); err != nil {
		t.Fatal(err)
	}
	for loop, tries := range map[string]string{"/l/one": "7", "/l/two": "8"} {
		if err := Keep(loop, []string{"--theme-tries", tries}); err != nil {
			t.Fatal(err)
		}
	}
	for at, want := range map[string]os.FileMode{path: 0o600, filepath.Dir(path): 0o700} {
		if info, err := os.Stat(at); err != nil || info.Mode().Perm() != want {
			t.Errorf("%s の許可 %v（%v のはず）: %v", at, info, want, err)
		}
	}
	if one, two := Kept("/l/one"), Kept("/l/two"); !slices.Equal(one, []string{"--theme-tries", "7"}) || !slices.Equal(two, []string{"--theme-tries", "8"}) {
		t.Fatalf("ループの控えが混ざる: %v %v", one, two)
	}
}

//declscope:core

package logfile_test

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/apps/desktop/infrastructure/logfile"
)

func write(t *testing.T) {
	t.Helper()
	f, err := logfile.Open()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("+"); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestOpenAppendsUpToTheLimitAndEmptiesAboveIt(t *testing.T) {
	for _, c := range []struct{ before, after int64 }{{0, 1}, {1 << 20, 1<<20 + 1}, {1<<20 + 1, 1}} {
		state := t.TempDir()
		t.Setenv("XDG_STATE_HOME", state)
		path := filepath.Join(state, "improvement-loop", "app.log")
		write(t)
		if err := os.Truncate(path, c.before); err != nil {
			t.Fatal(err)
		}
		write(t)
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Size() != c.after {
			t.Fatalf("%d: %d", c.before, info.Size())
		}
	}
}

func TestOpenNeverEmptiesWhatALinkPointsTo(t *testing.T) {
	state := t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)
	path, kept := filepath.Join(state, "improvement-loop", "app.log"), filepath.Join(t.TempDir(), "kept")
	if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o700), os.WriteFile(kept, nil, 0o600), os.Truncate(kept, 1<<20+1), os.Symlink(kept, path)); err != nil {
		t.Fatal(err)
	}
	write(t)
	if info, err := os.Stat(kept); err != nil || info.Size() != 1<<20+2 {
		t.Fatalf("リンクの先の中身が消えた: %v %v", info, err)
	}
}

func TestStampedPutsTheTimeBeforeEachLine(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	f, err := logfile.Open()
	if err != nil {
		t.Fatal(err)
	}
	line := []byte("環境を取れない\n")
	for range 2 {
		if n, err := logfile.Stamped(f).Write(line); err != nil || n != len(line) {
			t.Fatalf("%d %v", n, err)
		}
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^(\d{4}-\d\d-\d\dT\d\d:\d\d:\d\dZ 環境を取れない\n){2}$`).Match(body) {
		t.Fatalf("%q", body)
	}
	if _, err := logfile.Stamped(f).Write(line); err == nil {
		t.Fatal("閉じたファイルへ書けたことにした")
	}
}

func TestOpenFallsBackToTheHomeFolder(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_STATE_HOME", "")
	write(t)
	if _, err := os.Stat(filepath.Join(home, ".local", "state", "improvement-loop", "app.log")); err != nil {
		t.Fatal(err)
	}
}

//declscope:core

package loopctl

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestPick(t *testing.T) {
	for name, c := range map[string]struct {
		wanted    string
		installed []string
		want      string
	}{
		"組み立てた時の版":   {"0.8.0", []string{"0.7.0", "0.8.0", "0.9.0"}, "0.8.0"},
		"無ければ一番新しい版": {"0.8.0", []string{"0.9.0", "0.10.0", "0.2.0"}, "0.10.0"},
		"版の指定が空":     {"", []string{"1.0.0", "0.9.9"}, "1.0.0"},
		"版でない名は選ばない": {"0.8.0", []string{"tmp", "9.9", "1.2.x", "1.0.-1", "0.1.0"}, "0.1.0"},
		"1つも無い":      {"0.8.0", nil, ""},
		"版でない名しか無い":  {"0.8.0", []string{"current"}, ""},
		"0.0.0 だけある": {"0.8.0", []string{"0.0.0"}, "0.0.0"},
	} {
		got, ok := pick(c.wanted, c.installed)
		if got != c.want || ok != (c.want != "") {
			t.Errorf("%s: %q %v", name, got, ok)
		}
	}
}

func put(t *testing.T, home, version string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(home, version), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, version, binary), nil, mode); err != nil {
		t.Fatal(err)
	}
}

func TestLocateFollowsTheSameOrderAsTheInstaller(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("実行の許可を持たない OS")
	}
	home, data, user := t.TempDir(), t.TempDir(), t.TempDir()
	put(t, home, "0.1.0", 0o700)
	put(t, filepath.Join(data, guards), "0.2.0", 0o700)
	put(t, filepath.Join(user, ".local", "share", guards), "0.3.0", 0o700)
	t.Setenv("HOME", user)
	for _, c := range []struct{ bin, data, want string }{
		{home, data, filepath.Join(home, "0.1.0", binary)},
		{"", data, filepath.Join(data, guards, "0.2.0", binary)},
		{"", "", filepath.Join(user, ".local", "share", guards, "0.3.0", binary)},
	} {
		t.Setenv("LOOP_BIN_HOME", c.bin)
		t.Setenv("XDG_DATA_HOME", c.data)
		if got, err := Locate("9.9.9"); err != nil || got != c.want {
			t.Fatalf("%q %v", got, err)
		}
	}
}

func TestLocateSkipsWhatCannotRun(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("実行の許可を持たない OS")
	}
	home := t.TempDir()
	t.Setenv("LOOP_BIN_HOME", home)
	put(t, home, "0.9.0", 0o600)
	if _, err := Locate("0.9.0"); !errors.Is(err, ErrNotInstalled) {
		t.Fatal(err)
	}
	t.Setenv("LOOP_BIN_HOME", filepath.Join(home, "none"))
	if _, err := Locate("0.9.0"); !errors.Is(err, ErrNotInstalled) {
		t.Fatal(err)
	}
}

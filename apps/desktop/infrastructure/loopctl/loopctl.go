//declscope:core

package loopctl

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const (
	binary  = "loopctl"
	guards  = "improvement-loop-guards"
	parts   = 3
	runBits = 0o111
)

var ErrNotInstalled = errors.New("loopctl が入っていない")

// WHY: アプリの中の実行ファイルでランナーを再開すると、アプリを上げたときに周の途中で入れ替わる
func Locate(wanted string) (string, error) {
	home, err := binHome()
	if err != nil {
		return "", err
	}
	entries, err := os.ReadDir(home)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("loopctl のフォルダを読めない: %w", err)
	}
	var installed []string
	for _, e := range entries {
		info, err := os.Stat(filepath.Join(home, e.Name(), binary))
		if err == nil && info.Mode().IsRegular() && info.Mode().Perm()&runBits != 0 {
			installed = append(installed, e.Name())
		}
	}
	version, ok := pick(wanted, installed)
	if !ok {
		return "", fmt.Errorf("%w: %s", ErrNotInstalled, home)
	}
	return filepath.Join(home, version, binary), nil
}

// WHY: 入れる側（bin/install・loopctl-setup）と同じ順。違うと、入れた物を見つけられない
func binHome() (string, error) {
	if home := os.Getenv("LOOP_BIN_HOME"); home != "" {
		return home, nil
	}
	data := os.Getenv("XDG_DATA_HOME")
	if data == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("loopctl のフォルダの場所を引けない: %w", err)
		}
		data = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(data, guards), nil
}

func pick(wanted string, installed []string) (string, bool) {
	if slices.Contains(installed, wanted) {
		return wanted, true
	}
	best, found := "", []int(nil)
	for _, name := range installed {
		if v, ok := numbers(name); ok && slices.Compare(v, found) > 0 {
			best, found = name, v
		}
	}
	return best, found != nil
}

// WHY: 字のまま比べると、2桁になった番号を含む版が、1桁の版より古い扱いになる
func numbers(version string) ([]int, bool) {
	fields := strings.Split(version, ".")
	if len(fields) != parts {
		return nil, false
	}
	out := make([]int, 0, parts)
	for _, field := range fields {
		n, err := strconv.Atoi(field)
		if err != nil || n < 0 {
			return nil, false
		}
		out = append(out, n)
	}
	return out, true
}

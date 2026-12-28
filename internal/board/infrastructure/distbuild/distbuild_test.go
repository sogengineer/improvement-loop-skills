//declscope:core

package distbuild

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const boardFolder = "../../../../skills/improvement-loop/board"

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o700), os.WriteFile(path, []byte(body), 0o600)); err != nil {
		t.Fatal(err)
	}
}

func TestInputsMatchTheDockerIgnoreAllowList(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(boardFolder, ".dockerignore"))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{".dockerignore", "Dockerfile"}
	for _, line := range strings.Split(string(raw), "\n") {
		if name, ok := strings.CutPrefix(strings.TrimSpace(line), "!"); ok {
			want = append(want, name)
		}
	}
	got := inputs()
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("入力の一覧 %v が .dockerignore の %v と違う", got, want)
	}
}

func TestSameContentIsBuiltOnce(t *testing.T) {
	source, cache := t.TempDir(), filepath.Join(t.TempDir(), "board")
	for _, name := range inputs() {
		if name != "src" {
			write(t, filepath.Join(source, name), name)
		}
	}
	write(t, filepath.Join(source, "src", "a.ts"), "1")
	builds := 0
	build := func(from, to string) error {
		builds++
		body, err := os.ReadFile(filepath.Join(from, "src", "a.ts"))
		write(t, filepath.Join(to, "index.html"), string(body))
		return err
	}
	screen := func() string {
		t.Helper()
		dir, err := Screen(source, cache, build)
		if err != nil {
			t.Fatal(err)
		}
		return dir
	}
	first := screen()
	if again := screen(); again != first || builds != 1 {
		t.Fatalf("同じ中身を %d 回組み立てた: %s %s", builds, first, again)
	}
	write(t, filepath.Join(source, "src", "a.ts"), "2")
	changed := screen()
	if body, err := os.ReadFile(filepath.Join(changed, "index.html")); err != nil || string(body) != "2" || changed == first || builds != 2 {
		t.Fatalf("直した画面を組み立て直さない: %q %v %d 回", body, err, builds)
	}
	write(t, filepath.Join(source, "src", "a.ts"), "3")
	if _, err := Screen(source, cache, func(string, string) error { return errors.New("落ちた") }); err == nil {
		t.Fatal("組み立ての失敗を返さない")
	}
	if screen(); builds != 3 {
		t.Fatal("落ちた組み立てを、済んだ物として残した")
	}
	left, err := filepath.Glob(filepath.Join(cache, "build-*"))
	if err != nil || len(left) != 0 {
		t.Fatalf("組み立ての場所が残った: %v %v", left, err)
	}
}

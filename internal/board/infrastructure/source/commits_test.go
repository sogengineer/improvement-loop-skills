//declscope:core

package source

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// WHY: 手元の git の設定（署名など）を読むと、試験の結果が人の環境で変わる
func committed(t *testing.T, project, subject string) (full, short string) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	git := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", project, "-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q")
	git("commit", "-q", "--allow-empty", "-m", subject, "-m", "2行目からは出さない")
	return git("rev-parse", "HEAD"), git("rev-parse", "--short=7", "HEAD")
}

func TestSubjectsReadTheFirstLineByFullAndShortHashAndAskGitOnce(t *testing.T) {
	s, project, _ := newLoop(t)
	full, short := committed(t, project, "保存を直す")
	want := map[string]string{full: "保存を直す", short: "保存を直す"}
	if got := s.Subjects([]string{full, short}); !reflect.DeepEqual(got, want) {
		t.Fatalf("1行目 %v", got)
	}
	trace := filepath.Join(t.TempDir(), "trace")
	t.Setenv("GIT_TRACE", trace)
	if got := s.Subjects([]string{full, short}); !reflect.DeepEqual(got, want) {
		t.Fatalf("控えた1行目 %v", got)
	}
	if raw, err := os.ReadFile(trace); err == nil {
		t.Fatalf("2回目に git を起こした: %s", raw)
	}
}

// WHY: - で始まる字は git の引数になり、--output はファイルを書く
func TestSubjectsNeverHandGitAnythingButAHash(t *testing.T) {
	s, project, _ := newLoop(t)
	full, _ := committed(t, project, "保存を直す")
	dir := t.TempDir()
	trace, written := filepath.Join(dir, "trace"), filepath.Join(dir, "written")
	t.Setenv("GIT_TRACE", trace)
	bad := []string{"--output=" + written, "-n1", "HEAD", "main", "abc", "0123456g"}
	for _, text := range s.Subjects(bad) {
		if text != "" {
			t.Fatalf("ハッシュでない字の1行目 %q", text)
		}
	}
	if raw, err := os.ReadFile(trace); err == nil {
		t.Fatalf("ハッシュが1つも無いのに git を起こした: %s", raw)
	}
	if got := s.Subjects(append([]string{full}, bad...)); got[full] != "保存を直す" {
		t.Fatalf("混ぜて聞いた %v", got)
	}
	raw, err := os.ReadFile(trace)
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range bad {
		if strings.Contains(string(raw), " "+text) {
			t.Errorf("%q が git に渡った: %s", text, raw)
		}
	}
	if _, err := os.Stat(written); err == nil {
		t.Error("git がファイルを書いた")
	}
}

func TestSubjectsAreEmptyWithoutARepository(t *testing.T) {
	s, _, _ := newLoop(t)
	hash := strings.Repeat("a", 40)
	if got := s.Subjects([]string{hash}); !reflect.DeepEqual(got, map[string]string{hash: ""}) {
		t.Fatalf("リポジトリが無い: %v", got)
	}
}

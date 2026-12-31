//declscope:core

package makework

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestProgressPassesOnlyKnownStepsFromInsideTheJob(t *testing.T) {
	_, root := newTestStore(t)
	s := &Studio{root: root}
	dir := filepath.Join(root, jobsDir, "a")
	status := filepath.Join(dir, "work-1", "film", "status.json")
	if s.Progress("a") != nil {
		t.Fatal("フォルダが無いのに値がある")
	}
	write(t, filepath.Join(dir, orderName), "{}")
	started := time.UnixMilli(1_700_000_000_000).UTC()
	if err := os.Chtimes(filepath.Join(dir, orderName), started, started); err != nil {
		t.Fatal(err)
	}
	check := func(name, want string) {
		t.Helper()
		if got := s.Progress("a"); got == nil || got.Step != want || got.StartedAt != started.UnixMilli() {
			t.Fatalf("%s: %+v", name, got)
		}
	}
	check("ファイルが無い", "reading")
	for _, step := range []string{"reading", "script", "voice", "drawing", "rendering"} {
		write(t, status, `{"step":"`+step+`"}`)
		check(step, step)
	}
	write(t, status, `{`)
	check("壊れている", "reading")
	write(t, status, `{"step":"mystery"}`)
	check("知らない字", "reading")
	outside := filepath.Join(t.TempDir(), "status.json")
	write(t, outside, `{"step":"voice"}`)
	if err := os.Remove(status); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, status); err != nil {
		t.Fatal(err)
	}
	check("外を指すリンク", "reading")
}

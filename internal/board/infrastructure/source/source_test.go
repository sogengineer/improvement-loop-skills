//declscope:core

package source

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/settings"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/oslock"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/recordfile"
)

func newLoop(t *testing.T) (s *Source, project, loop string) {
	t.Helper()
	root := t.TempDir()
	project, loop = filepath.Join(root, "project"), filepath.Join(root, "harness")
	config, body := filepath.Join(root, "config.yaml"), []byte("reports-dir: "+root+"\nproject-dir: "+project+"\n")
	if err := errors.Join(os.MkdirAll(project, 0o700), os.MkdirAll(loop, 0o700), os.WriteFile(config, body, 0o600), os.WriteFile(settings.Pinned(loop), body, 0o600)); err != nil {
		t.Fatal(err)
	}
	return &Source{Loop: loop}, project, loop
}

func TestReadingKeepsTheUnreadableLinesOfTheRecord(t *testing.T) {
	s, _, loop := newLoop(t)
	path := settings.Record(loop)
	line, err := recordfile.EncodeLine(domain.NewLoopStartedEntry(1, "go-2", "digest", 1))
	if err != nil {
		t.Fatal(err)
	}
	before := string(line) + "\n読めない行\n"
	if err := os.WriteFile(path, []byte(before), 0o600); err != nil {
		t.Fatal(err)
	}
	snap, err := s.Read()
	if err != nil || len(snap.Entries) != 1 {
		t.Fatalf("読めた行 %d: %v", len(snap.Entries), err)
	}
	if after, err := os.ReadFile(path); err != nil || string(after) != before {
		t.Fatalf("見るだけで記録が変わった: %q %v", after, err)
	}
}

func TestHeldFollowsTheRunnerLock(t *testing.T) {
	s, _, loop := newLoop(t)
	held := func(want bool) {
		t.Helper()
		if snap, err := s.Read(); err != nil || snap.Held != want {
			t.Fatalf("ランナーのロック %v（%v のはず）: %v", snap.Held, want, err)
		}
	}
	held(false)
	path := oslock.RunnerLock(loop)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	lock, err := oslock.TryLock(path)
	if err != nil {
		t.Fatal(err)
	}
	held(true)
	if err := lock.Close(); err != nil {
		t.Fatal(err)
	}
	held(false)
}

// WHY: ランナーは始めたときの写しの席で動くので、後から書き換えた設定の名を出さない
func TestTheReviewerComesFromTheConfigTheLoopStartedWith(t *testing.T) {
	s, project, loop := newLoop(t)
	body := "reports-dir: " + filepath.Dir(loop) + "\nproject-dir: " + project + "\nsecond-opinion-command: "
	write := func(path, command string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(body+command+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for started, want := range map[string]string{"codex exec": "codex", "claude -p": ""} {
		write(settings.Pinned(loop), started)
		write(filepath.Join(filepath.Dir(loop), "config.yaml"), "other run")
		if snap, err := s.Read(); err != nil || snap.Reviewer != want {
			t.Errorf("%s: レビューの名 %q（%q のはず）: %v", started, snap.Reviewer, want, err)
		}
	}
}

func TestGitIsReadOnceWhileTheCopyIsFresh(t *testing.T) {
	s, project, _ := newLoop(t)
	git := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", project}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	git("init", "-q")
	git("remote", "add", "origin", "https://user:secret@github.com/o/one.git")
	read := func(want string) {
		t.Helper()
		snap, err := s.Read()
		if err != nil || snap.PullBase != want {
			t.Fatalf("PR の場所 %q（%q のはず）: %v", snap.PullBase, want, err)
		}
	}
	read("https://github.com/o/one")
	git("remote", "set-url", "origin", "git@github.com:o/two.git")
	read("https://github.com/o/one")
	for _, m := range s.git.known {
		m.readAt -= gitKeptInstant
	}
	read("https://github.com/o/two")
}

const gitKeptInstant = 10_000

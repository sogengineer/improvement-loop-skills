//declscope:core

package worktree

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

var japanese = regexp.MustCompile(`[\p{Hiragana}\p{Katakana}\p{Han}（）「」、。・]`)

func speaks(t *testing.T, err error, ja, en string) {
	t.Helper()
	if err == nil {
		t.Errorf("誤りが無い（期待 %q）", ja)
		return
	}
	got := message.FromError(err)
	if !strings.HasPrefix(got.In(message.Japanese), ja) || !strings.HasPrefix(got.In(message.English), en) || japanese.MatchString(got.In(message.English)) {
		t.Errorf("%q・%q（期待 %q・%q）", got.In(message.Japanese), got.In(message.English), ja, en)
	}
}

func printed(t *testing.T, do func()) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "stderr")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	real := os.Stderr
	os.Stderr = f
	defer func() { os.Stderr = real }()
	do()
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestWhatTheWorktreePrintsIsInTheLanguageOfTheLoop(t *testing.T) {
	for want, language := range map[string][]message.Language{"前の試行の残りを refs/loop-leftovers/": nil,
		"Saved what the previous attempt left in refs/loop-leftovers/": {message.English}} {
		project := repo(t)
		if err := os.WriteFile(filepath.Join(project, "left"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
		w := NewWorktree(project, "main", language...)
		prepare := func() {
			if err := w.Prepare(context.Background(), project, "main"); err != nil {
				t.Error(err)
			}
		}
		got := printed(t, prepare)
		if !strings.HasPrefix(got, want) || japanese.MatchString(got) != (language == nil) {
			t.Errorf("片付けの文 %q（期待 %q）", got, want)
		}
	}
	t.Setenv("PATH", t.TempDir())
	for want, language := range map[string][]message.Language{"df で空きを測れない: ": nil, "Cannot measure the free space with df: ": {message.English}} {
		dir := t.TempDir()
		got := printed(t, func() {
			if _, err := NewWorktree("", "", language...).FreeSpace(context.Background(), dir); err == nil {
				t.Error("df が無いのに測れた")
			}
		})
		if !strings.HasPrefix(got, want) || japanese.MatchString(got) != (language == nil) {
			t.Errorf("空きの文 %q（期待 %q）", got, want)
		}
	}
}

func TestWorktreeErrorsSpeakBothLanguages(t *testing.T) {
	project := repo(t)
	w := NewWorktree(project, "main")
	_, err := w.Head(t.TempDir())
	speaks(t, err, "git rev-parse HEAD: ", "git rev-parse HEAD: ")
	_, err = w.Where(project, "feature/none")
	speaks(t, err, "ブランチ feature/none の作業の場所が無い", "There is no workspace for branch feature/none")
	speaks(t, w.Prepare(context.Background(), project, "feature/other"),
		"作業の場所 "+project+" はブランチ main にある（feature/other ではない）",
		"The workspace "+project+" is on branch main (not feature/other)")
}

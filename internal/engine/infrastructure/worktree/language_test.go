//declscope:core

package worktree

import (
	"context"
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

func TestWorktreeErrorsSpeakBothLanguages(t *testing.T) {
	project := repo(t)
	w := NewWorktree(project, "main")
	_, err := w.Head(t.TempDir())
	speaks(t, err, "git rev-parse HEAD: ", "git rev-parse HEAD: ")
	_, err = w.Where(project, "feature/none")
	speaks(t, err, "ブランチ feature/none の作業の場所が無い", "There is no work folder for branch feature/none")
	speaks(t, w.Prepare(context.Background(), project, "feature/other"),
		"作業の場所 "+project+" はブランチ main にある（feature/other ではない）",
		"The work folder "+project+" is on branch main (not feature/other)")
}

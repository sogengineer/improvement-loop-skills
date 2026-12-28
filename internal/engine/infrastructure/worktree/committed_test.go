//declscope:core

package worktree

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
)

// WHY: PR を読む人はコミットに入った文書しか開けない。日本語の名の文書も確かめる
func TestThePullBodyMayOnlyPointAtCommittedDocuments(t *testing.T) {
	dir := repo(t)
	g := NewWorktree(dir, "main")
	refused := func(text string) []string {
		var out []string
		for _, p := range wrap.PullBodyProblems(text, 0, nil, func(doc string) bool { return g.Committed(dir, doc) }) {
			if strings.HasPrefix(p, "本文が指す ") {
				out = append(out, strings.Fields(p)[1])
			}
		}
		return out
	}
	if err := os.Mkdir(filepath.Join(dir, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"docs/済み.md", "docs/decisions.md"} {
		write(t, dir, name, "x")
	}
	if err := os.MkdirAll(filepath.Join(dir, "sub", "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, dir, "sub/docs/設計.md", "x")
	sh(t, dir, "add", "docs", "sub")
	sh(t, dir, "commit", "-q", "-m", "docs")
	write(t, dir, "docs/local.md", "x")
	for text, want := range map[string]string{
		"詳しくは docs/済み.md と `docs/decisions.md`、「docs/済み.md」に書きました。": "",
		"[sub/docs/設計.md](sub/docs/設計.md) に書きました。":                  "",
		"\"sub/docs/設計.md\" と 'sub/docs/設計.md' に書きました。":             "",
		"docs/済み.mdとdocs/decisions.mdに書きました。":                       "",
		"理由は docs/local.md に書きました。":                                 "docs/local.md",
		"理由は docs/設計.md に書きました。":                                    "docs/設計.md",
		"（docs/設計.md）、docs/済み.md。":                                  "docs/設計.md",
	} {
		if got := strings.Join(refused(text), ","); got != want {
			t.Errorf("%q: 断った文書 %q（期待 %q）", text, got, want)
		}
	}
}

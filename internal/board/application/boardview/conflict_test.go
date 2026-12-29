//declscope:core

package boardview_test

import (
	"reflect"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardview"
)

func TestConflictsCountDocumentsWithoutTheirNamesAndCutAtFive(t *testing.T) {
	for _, c := range []struct {
		paths, shown []string
		more, doc    int
	}{
		{},
		{paths: []string{"a.md", "x/b.Md", "c.MD", "md", "a.mdx"}, shown: []string{"md", "a.mdx"}, doc: 3},
		{paths: []string{"6", "5", "4", "3", "2", "1", "z.md"}, shown: []string{"6", "5", "4", "3", "2"}, more: 1, doc: 1},
	} {
		want := boardview.PullConflicts{Known: true, Files: []boardview.ConflictFile{}, More: c.more, Documents: c.doc}
		for _, p := range c.shown {
			want.Files = append(want.Files, boardview.ConflictFile{Path: p})
		}
		if got := boardview.ConflictsIn(c.paths); !reflect.DeepEqual(got, want) {
			t.Errorf("%v: %+v", c.paths, got)
		}
	}
}

func TestCommitTitlesCarryTheNumberOfTheMergedPull(t *testing.T) {
	const merge = "Merge pull request #12 from o/b"
	for _, c := range []struct{ subject, body, want string }{
		{"保存を直す", "本文は出さない", "保存を直す"},
		{"保存を直す（`a/b.go`）", "", "保存を直す"},
		{"  ", "", "題の無いもの"},
		{merge, "\n保存を直す（`a/b.go`）\n2行目", "保存を直す（#12）"},
		{merge, "", "題の無いもの（#12）"},
		{"Merge branch 'main'", "本文", "Merge branch 'main'"},
	} {
		if got := boardview.CommitTitle(c.subject, c.body, ""); got != c.want {
			t.Errorf("%q %q: %q（%q のはず）", c.subject, c.body, got, c.want)
		}
	}
}

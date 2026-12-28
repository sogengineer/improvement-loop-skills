//declscope:core

package boardrecord

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"golang.org/x/sync/errgroup"

	"github.com/sogengineer/improvement-loop-skills/internal/board/domain/pulls"
)

func stateAt(t *testing.T) string {
	t.Helper()
	state := t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)
	return filepath.Join(state, "improvement-loop", "board.jsonl")
}

func mark(number int) pulls.Mark {
	return pulls.NewMark(1000, "o/r", number, pulls.KindApprove, "h", "p").Into("main")
}

func read(t *testing.T) []pulls.Mark {
	t.Helper()
	got, err := New().Marks()
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestMarksAreReadBackInOrderAndPrivate(t *testing.T) {
	path := stateAt(t)
	if got := read(t); len(got) != 0 {
		t.Fatal(got)
	}
	want := []pulls.Mark{mark(2), pulls.NewMark(900, "o/r", 1, pulls.KindWithdraw, "h", "").Into("main")}
	for _, m := range want {
		if err := New().Append(m); err != nil {
			t.Fatal(err)
		}
	}
	if got := read(t); !slices.Equal(got, want) {
		t.Fatalf("%+v", got)
	}
	for file, mode := range map[string]os.FileMode{path: 0o600, filepath.Dir(path): 0o700} {
		info, err := os.Stat(file)
		if err != nil || info.Mode().Perm() != mode {
			t.Errorf("%s: %v %v", file, info.Mode(), err)
		}
	}
}

func TestBrokenLinesAreSkippedAndDoNotSwallowTheNextOne(t *testing.T) {
	path := stateAt(t)
	if err := New().Append(mark(1)); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	raw = append(raw, "not json\nnull\n{\"kind\":\"merge\",\"number\":5}\n{\"at\":1,\"kind\":\"appr"...)
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := New().Append(mark(2)); err != nil {
		t.Fatal(err)
	}
	if got := read(t); !slices.Equal(got, []pulls.Mark{mark(1), mark(2)}) {
		t.Fatalf("%+v", got)
	}
}

func TestMarksWrittenAtTheSameTimeAreAllKept(t *testing.T) {
	stateAt(t)
	var all errgroup.Group
	all.SetLimit(8)
	for i := 1; i <= 40; i++ {
		number := i
		all.Go(func() error { return New().Append(mark(number)) })
	}
	if err := all.Wait(); err != nil {
		t.Fatal(err)
	}
	if got := read(t); len(got) != 40 {
		t.Fatal(len(got))
	}
}

func TestAPlaceThatCannotBeWrittenIsAnError(t *testing.T) {
	path := stateAt(t)
	if err := os.WriteFile(filepath.Dir(path), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := New().Append(mark(1)); err == nil {
		t.Fatal("書けたことになった")
	}
	if _, err := New().Marks(); err == nil {
		t.Fatal("読めたことになった")
	}
}

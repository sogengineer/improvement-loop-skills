//declscope:core

package source

import (
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/sync/errgroup"
	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardview"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/settings"
)

// WHY: 受け箱の場所は写しから引くので、今の設定には別の場所を書いておく
func inboxSite(t *testing.T, root string) (s boardview.LoopSource, dir string) {
	t.Helper()
	config := put(t, root, "a", "requests-dir: "+filepath.Join(root, "elsewhere")+"\n")
	return (&Finder{Configs: []string{config}, Log: io.Discard}).List()[0], filepath.Join(root, "a", "requests")
}

// WHY: リンクの先でなくリンクそのものを比べないと、付け替えを見落とす
func filesIn(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		switch {
		case err != nil || d.IsDir():
			return err
		case d.Type()&fs.ModeSymlink != 0:
			to, err := os.Readlink(path)
			out[path] = "-> " + to
			return err
		}
		raw, err := os.ReadFile(path)
		out[path] = string(raw)
		return err
	})
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	return out
}

// WHY: 名には置いた日が入る。試験の側で名を組み立てると、日付の替わり目に流したときだけ落ちる
func placed(t *testing.T, s boardview.LoopSource, dir, title, body string) (name string) {
	t.Helper()
	before := filesIn(t, dir)
	if err := s.Place(title, body); err != nil {
		t.Fatal(err)
	}
	for path := range filesIn(t, dir) {
		if _, old := before[path]; !old {
			name = filepath.Base(path)
		}
	}
	if !boardview.RequestName(name) {
		t.Fatalf("置いた要求の名 %q", name)
	}
	return name
}

func queuedNames(list []boardview.Queued) []string {
	out := make([]string, 0, len(list))
	for _, q := range list {
		out = append(out, q.Name)
	}
	slices.Sort(out)
	return out
}

func TestARequestIsPlacedInTheInboxOfThePinnedConfigAndNeverOverwrites(t *testing.T) {
	isolate(t, "exit 1")
	root := t.TempDir()
	s, dir := inboxSite(t, root)
	first, second := placed(t, s, dir, "題", "本文"), placed(t, s, dir, "二つ目", "")
	if got := filesIn(t, dir); len(got) != 2 || got[filepath.Join(dir, first)] != "# 題\n\n本文\n" {
		t.Fatalf("置いた物 %v", got)
	}
	if err := s.Cancel(second); err != nil {
		t.Fatal(err)
	}
	third := placed(t, s, dir, "三つ目", "")
	snap, err := s.Read()
	if err != nil {
		t.Fatal(err)
	}
	if got := queuedNames(snap.Inbox); third == second || !slices.Equal(got, []string{first, third}) {
		t.Fatalf("取り消した番号を使い回した: %v", got)
	}
	var both errgroup.Group
	both.SetLimit(2)
	for range [2]struct{}{} {
		both.Go(func() error { return s.Place("同時", "") })
	}
	if err := both.Wait(); err != nil {
		t.Fatal(err)
	}
	if got := filesIn(t, dir); len(got) != 5 {
		t.Fatalf("同時に置いた物が残らない %v", got)
	}
	if _, err := os.Stat(filepath.Join(root, "elsewhere")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("今の設定の受け箱に置いた")
	}
}

// WHY: 別のループの記録は消しておく。取り違えて読むと、記録の行が無くなるので分かる
func TestTheChosenLoopIsReadAndWrittenEvenAfterTheConfigPointsElsewhere(t *testing.T) {
	isolate(t, "exit 1")
	root := t.TempDir()
	config, other := put(t, root, "a", ""), put(t, root, "b", "")
	chosen := (&Finder{Configs: []string{config}, Log: io.Discard}).List()[0]
	raw, errRaw := os.ReadFile(other)
	given, errGiven := settings.Read(other)
	if err := errors.Join(errRaw, errGiven, os.Remove(settings.Record(given.Loop))); err != nil {
		t.Fatal(err)
	}
	write(t, config, string(raw))
	mine, theirs := filepath.Join(root, "a", "requests"), filepath.Join(root, "b", "requests")
	name := placed(t, chosen, mine, "題", "")
	if got := filesIn(t, theirs); len(got) != 0 {
		t.Fatalf("別のループに置いた: %v", got)
	}
	write(t, filepath.Join(theirs, name), "# 別のループの要求\n")
	before := filesIn(t, theirs)
	if snap, err := chosen.Read(); err != nil || len(snap.Entries) != 1 || len(snap.Inbox) != 1 || snap.Inbox[0].Title != "題" {
		t.Fatalf("選んだループを読めていない: %d 行 %+v %v", len(snap.Entries), snap.Inbox, err)
	}
	if err := chosen.Cancel(name); err != nil {
		t.Fatal(err)
	}
	if got := filesIn(t, mine); len(got) != 1 || got[filepath.Join(mine, "."+name)] == "" {
		t.Fatalf("選んだループの要求を取り消せていない: %v", got)
	}
	if got := filesIn(t, theirs); !maps.Equal(got, before) {
		t.Fatalf("別のループの受け箱が変わった: %v", got)
	}
}

func TestOnlyRequestsOfThisBoardAreListed(t *testing.T) {
	isolate(t, "exit 1")
	s, dir := inboxSite(t, t.TempDir())
	if snap, err := s.Read(); err != nil || len(snap.Inbox) != 0 {
		t.Fatalf("受け箱が無い: %v %v", snap.Inbox, err)
	}
	for _, name := range []string{"memo.md", "2026-01-02-board-1.md.bak", ".2026-01-02-board-2.md", "2026-01-02-board-0.md", ".board-writing-1"} {
		write(t, filepath.Join(dir, name), "# 別の物\n")
	}
	write(t, filepath.Join(dir, "2026-01-02-board-3.md", "in"), "x")
	write(t, filepath.Join(dir, "2026-01-02-board-4.md"), "# 題の行\n\n# 本文の行\n"+strings.Repeat("長", 4000))
	if err := os.Symlink(filepath.Join(dir, "memo.md"), filepath.Join(dir, "2026-01-02-board-5.md")); err != nil {
		t.Fatal(err)
	}
	snap, err := s.Read()
	if err != nil || len(snap.Inbox) != 1 || snap.Inbox[0].Name != "2026-01-02-board-4.md" || snap.Inbox[0].Title != "題の行" || snap.Inbox[0].At == 0 {
		t.Fatalf("並ぶ物 %+v %v", snap.Inbox, err)
	}
}

func TestACancelledRequestStaysUnderAHiddenName(t *testing.T) {
	isolate(t, "exit 1")
	s, dir := inboxSite(t, t.TempDir())
	const name = "2026-01-02-board-1.md"
	write(t, filepath.Join(dir, name), "# 題\n")
	if err := s.Cancel(name); err != nil {
		t.Fatal(err)
	}
	if got := filesIn(t, dir); !maps.Equal(got, map[string]string{filepath.Join(dir, "."+name): "# 題\n"}) {
		t.Fatalf("取り消した後 %v", got)
	}
	for _, again := range []string{name, "2026-01-02-board-9.md"} {
		if err := s.Cancel(again); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s: 無い物は ErrNotExist: %v", again, err)
		}
	}
	write(t, filepath.Join(dir, name), "# 後の物\n")
	if err := s.Cancel(name); err == nil || filesIn(t, dir)[filepath.Join(dir, "."+name)] != "# 題\n" {
		t.Fatalf("取り消した物を上書きした: %v", err)
	}
}

func TestCancellingAnyNameTouchesOnlyRequestsOfThisBoard(t *testing.T) {
	isolate(t, "exit 1")
	root := t.TempDir()
	s, dir := inboxSite(t, root)
	const own = "2026-01-02-board-1.md"
	others := []string{"memo.md", ".2026-01-02-board-2.md", "../outside.md", "../2026-01-02-board-3.md", "sub/2026-01-02-board-4.md"}
	for _, name := range append([]string{own}, others...) {
		write(t, filepath.Join(dir, name), "中身 "+name)
	}
	if err := os.Symlink(filepath.Join(dir, "memo.md"), filepath.Join(dir, "2026-01-02-board-5.md")); err != nil {
		t.Fatal(err)
	}
	names := append([]string{"2026-01-02-board-5.md", "..", ".", "", "/etc/hosts"}, others...)
	before := filesIn(t, filepath.Join(root, "a"))
	rapid.Check(t, func(r *rapid.T) {
		name := rapid.OneOf(rapid.String(), rapid.SampledFrom(names)).Draw(r, "name")
		if name == own {
			return
		}
		if err := s.Cancel(name); err == nil {
			r.Fatalf("%q を取り消せた", name)
		}
		if got := filesIn(t, filepath.Join(root, "a")); !maps.Equal(got, before) {
			r.Fatalf("%q で中身が変わった: %v", name, got)
		}
	})
}

func TestPlacingAddsExactlyOneRequestAndChangesNothingElse(t *testing.T) {
	isolate(t, "exit 1")
	s, dir := inboxSite(t, t.TempDir())
	write(t, filepath.Join(dir, "memo.md"), "前からある物")
	rapid.Check(t, func(r *rapid.T) {
		before, listed := filesIn(t, dir), len(inboxOf(dir))
		if err := s.Place(rapid.String().Draw(r, "title"), rapid.String().Draw(r, "body")); err != nil {
			r.Fatal(err)
		}
		after := filesIn(t, dir)
		for path, body := range before {
			if after[path] != body {
				r.Fatalf("前からある %s が変わった", path)
			}
		}
		if len(after) != len(before)+1 || len(inboxOf(dir)) != listed+1 {
			r.Fatalf("増えた数: ファイル %d→%d、受け箱 %d→%d", len(before), len(after), listed, len(inboxOf(dir)))
		}
	})
}

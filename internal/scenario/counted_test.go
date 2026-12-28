//go:build unix

//declscope:namespace counted

package scenario

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/progress"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/agent"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/outcomefile"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/worktree"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

const (
	countedNoCrash = 0
	countedBoth    = "mine/both.txt"
)

// WHY: 取り込みのコミットができた直後の git を落とす。替え玉で落とすと、git に残る書きかけを見逃す
const countedCrashHook = `#!/bin/sh
at="$(git rev-parse --path-format=absolute --git-common-dir)/crash-at"
[ -z "$COUNTED_AGENT" ] && [ -f "$at" ] || exit 0
left=$(($(cat "$at") - 1))
echo "$left" >"$at"
[ "$left" -ne 0 ] || kill -9 "$PPID"
`

const countedAgent = `cat >/dev/null
theme="$1"
shift
for from in main "$theme"; do
  git merge-base --is-ancestor "$from" HEAD || git merge -q -X ours -m "mine: 衝突を解いた" "$from" || exit 1
done
for file; do
  mkdir -p "$(dirname "$file")" && echo "mine $(git rev-parse HEAD)" >"$file" && git add "$file" && git commit -q -m "mine: $file" || exit 1
done
echo 返答
`

type countedStory struct {
	*world
	o                         shape.Order
	themeDir, otherDir, other string
	files                     int
}

func countedWorld(t *testing.T) *world {
	t.Helper()
	w := worldBuild(t)
	for _, kv := range w.env {
		// WHY: 本番の git の口は試験のプロセスの環境を読む。実行者の設定が混ざると取り込みの結果が変わる
		if key, value, _ := strings.Cut(kv, "="); strings.HasPrefix(key, "GIT_") {
			t.Setenv(key, value)
		}
	}
	hook := filepath.Join(w.project, ".git", "hooks", "post-merge")
	if err := os.MkdirAll(filepath.Dir(hook), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(hook, []byte(countedCrashHook), 0o700); err != nil {
		t.Fatal(err)
	}
	return w
}

func countedNew(w *world, theme, slice string) *countedStory {
	w.t.Helper()
	c := &countedStory{world: w, themeDir: filepath.Join(w.root, theme), otherDir: filepath.Join(w.root, theme+"-other"),
		o: shape.Order{Round: 1, Theme: theme, Slice: slice, Step: domain.StepImplement, Project: w.project}}
	c.other = wrap.ThemeBranch(c.o) + "-other"
	c.o.Lane, c.o.Cwd = progress.ThemeLane(1, theme), c.themeDir
	if slice != "" {
		c.o.Lane, c.o.Cwd = progress.SliceLane(1, theme, slice), filepath.Join(w.root, theme+"-"+slice)
	}
	w.git(w.project, "worktree", "add", "-q", "-b", wrap.ThemeBranch(c.o), c.themeDir, "main")
	return c
}

func (c *countedStory) put(dir, file string) {
	c.t.Helper()
	path := filepath.Join(dir, file)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		c.t.Fatal(err)
	}
	c.files++
	if err := os.WriteFile(path, []byte(fmt.Sprintf("ほか %s %d\n", c.o.Theme, c.files)), 0o600); err != nil {
		c.t.Fatal(err)
	}
	c.git(dir, "add", file)
	c.git(dir, "commit", "-q", "-m", "ほか: "+file)
}

func (c *countedStory) mainPuts(file string) {
	c.t.Helper()
	c.put(c.project, file)
	c.git(c.project, "push", "-q", "origin", "main")
}

func (c *countedStory) otherJoins(caughtUp bool, file string) {
	c.t.Helper()
	if _, err := os.Stat(c.otherDir); err != nil {
		c.git(c.project, "worktree", "add", "-q", "-b", c.other, c.otherDir, wrap.ThemeBranch(c.o))
	}
	if caughtUp {
		c.git(c.otherDir, "merge", "-q", "-X", "ours", "--no-edit", wrap.ThemeBranch(c.o))
	}
	c.put(c.otherDir, file)
	if _, err := worktree.NewWorktree(c.project, "main").MergeInto(context.Background(), c.themeDir, c.other, "ほかのスライスを取り込んだ"); err != nil {
		c.t.Fatal(err)
	}
}

func (c *countedStory) mine() []string {
	return strings.Fields(c.git(c.o.Cwd, "log", "--reverse", "--topo-order", "--format=%H", "--grep=^mine: "))
}

// WHY: crashAt 回目の取り込みの直後に落とす。取り込みがそれより少なければ、結果を捨てて、書く直前に落ちた形にする
func (c *countedStory) attempt(crashAt int, refused bool, files ...string) *result.Implement {
	c.t.Helper()
	c.o.Token++
	c.o.ResultPath = filepath.Join(c.root, fmt.Sprintf("%s-%d.json", c.o.Theme, c.o.Token))
	left := filepath.Join(c.project, ".git", "crash-at")
	if err := os.WriteFile(left, []byte(strconv.Itoa(crashAt)), 0o600); err != nil {
		c.t.Fatal(err)
	}
	err := wrap.Run(context.Background(), wrap.Deps{Worktree: worktree.NewWorktree(c.project, "main"), Outcomes: outcomefile.NewWriter(), MainRef: "main",
		Agent:       agent.NewPlainAgent(append([]string{"/bin/sh", "-c", countedAgent, "sh", wrap.ThemeBranch(c.o)}, files...), append(slices.Clone(c.env), "COUNTED_AGENT=1")),
		FreeSlot:    func() {},
		Entries:     func() ([]domain.Entry, error) { return nil, nil },
		Declared:    func([]domain.Entry, int, string, string) []string { return []string{"mine/"} },
		RenderBrief: func(domain.StepID, wrap.BriefInputs) (string, error) { return "依頼", nil },
		CheckReply: func(domain.StepID, string) (*result.Step, []string) {
			if refused {
				return nil, []string{"形が違う"}
			}
			return &result.Step{Implement: &result.Implement{}}, nil
		},
	}, c.o)
	after, readErr := os.ReadFile(left)
	if readErr = errors.Join(readErr, os.Remove(left)); readErr != nil {
		c.t.Fatal(readErr)
	}
	if killed := crashAt > 0 && strings.TrimSpace(string(after)) == "0"; killed != (err != nil) {
		c.t.Fatalf("試行 %d: 落としたか %v・誤り %v", c.o.Token, killed, err)
	}
	if crashAt > 0 {
		return nil
	}
	out, _, err := outcomefile.NewReader().Read(c.o.ResultPath)
	if err != nil {
		c.t.Fatal(err)
	}
	if refused {
		return nil
	}
	if out.Result == nil || out.Result.Implement == nil {
		c.t.Fatalf("試行 %d: 結果が無い: %+v", c.o.Token, out)
	}
	if impl := out.Result.Implement; !impl.Merged || !slices.Equal(impl.Commits, c.mine()) {
		c.t.Fatalf("試行 %d: 取り込めた %v・数えたコミット %v（エージェントが作ったのは %v）\n%s", c.o.Token, impl.Merged, impl.Commits, c.mine(),
			c.git(c.o.Cwd, "log", "--graph", "--oneline", "-20"))
	}
	return out.Result.Implement
}

func (c *countedStory) counts(want int) {
	c.t.Helper()
	if got := c.attempt(countedNoCrash, false); len(got.Commits) != want {
		c.t.Fatalf("数えたコミット %v（欲しいのは %d 件）", got.Commits, want)
	}
}

func TestASliceThatCrashedRightAfterJoiningTheThemeKeepsItsCommits(t *testing.T) {
	c := countedNew(countedWorld(t), "a", "s1")
	c.attempt(1, false, "mine/1.txt", "mine/2.txt")
	if theme := c.git(c.themeDir, "rev-parse", "HEAD"); theme != c.git(c.o.Cwd, "rev-parse", "HEAD") {
		t.Fatal("テーマへ取り込む前に落ちた")
	}
	c.otherJoins(false, "other/1.txt")
	c.counts(2)
}

func TestAMainTakeInThatCrashedIsNotCountedAsTheAgentsCommit(t *testing.T) {
	c := countedNew(countedWorld(t), "a", "")
	c.attempt(countedNoCrash, true, "mine/1.txt")
	c.mainPuts("main.txt")
	c.attempt(1, false)
	c.counts(1)
}

func TestASliceDoesNotCountTheCommitsOfAnotherSliceThatJoinedBetweenAttempts(t *testing.T) {
	c := countedNew(countedWorld(t), "a", "s1")
	c.attempt(countedNoCrash, true)
	c.otherJoins(true, "other/1.txt")
	c.counts(0)
}

func TestANewSliceStartsAtTheThemeWithoutATakeInCommit(t *testing.T) {
	c := countedNew(countedWorld(t), "a", "s1")
	c.otherJoins(true, "other/1.txt")
	theme := c.git(c.themeDir, "rev-parse", "HEAD")
	c.attempt(countedNoCrash, false, "mine/1.txt")
	if parent := c.git(c.o.Cwd, "rev-parse", "HEAD^"); parent != theme {
		t.Fatalf("スライスの最初のコミットの親 %s（テーマの先頭 %s のはず）", parent, theme)
	}
}

func TestAMergeTheAgentMadeToResolveAConflictIsCountedAfterACrash(t *testing.T) {
	w := countedWorld(t)
	c := countedNew(w, "a", "s1")
	c.attempt(countedNoCrash, true, countedBoth)
	c.otherJoins(false, countedBoth)
	c.attempt(1, false)
	c.counts(2)
	c = countedNew(w, "b", "main-1")
	c.put(c.themeDir, countedBoth)
	c.mainPuts(countedBoth)
	c.attempt(1, false)
	c.counts(1)
}

func TestOnlyTheAgentsCommitsAreCountedWhereverTheAttemptsBeforeCrashed(t *testing.T) {
	// WHY: 1回が git を何十回も起こすので、既定の100回のままだとこの試験だけで40秒を超える
	checks := flag.Lookup("rapid.checks").Value.String()
	t.Cleanup(func() {
		if err := flag.Set("rapid.checks", checks); err != nil {
			t.Error(err)
		}
	})
	if err := flag.Set("rapid.checks", "40"); err != nil {
		t.Fatal(err)
	}
	w, n := countedWorld(t), 0
	rapid.Check(t, func(rt *rapid.T) {
		n++
		c := countedNew(w, "r"+strconv.Itoa(n), rapid.SampledFrom([]string{"", "s1", "main-1"}).Draw(rt, "slice"))
		file := func(dir string) string {
			c.files++
			return rapid.SampledFrom([]string{countedBoth, fmt.Sprintf("%s/%d.txt", dir, c.files)}).Draw(rt, "file")
		}
		for last := rapid.IntRange(2, 3).Draw(rt, "attempts"); last > 0; last-- {
			if rapid.Bool().Draw(rt, "main が進む") {
				c.mainPuts(file("main"))
			}
			if c.o.Slice == "s1" && rapid.Bool().Draw(rt, "ほかのスライスが入る") {
				c.otherJoins(rapid.Bool().Draw(rt, "ほかのスライスがテーマを取り込み済み"), file("other"))
			}
			var files []string
			for i := rapid.IntRange(0, 2).Draw(rt, "commits"); i > 0; i-- {
				files = append(files, file("mine"))
			}
			crashAt, refused := countedNoCrash, false
			if last > 1 {
				crashAt, refused = rapid.IntRange(countedNoCrash, 4).Draw(rt, "落ちる所"), rapid.Bool().Draw(rt, "refused")
			}
			if c.attempt(crashAt, refused, files...) != nil {
				return
			}
		}
		rt.Fatal("最後の試行が結果を書いていない")
	})
}

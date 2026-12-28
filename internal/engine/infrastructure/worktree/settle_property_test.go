//declscope:core

package worktree

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"

	"pgregory.net/rapid"
)

func TestALeftoverOfACrashedAttemptNeverBlocksTheNextMerge(t *testing.T) {
	project := repo(t)
	write(t, project, "human.txt", "人の手元の変更\n")
	g := NewWorktree(project, "main")
	ctx := context.Background()
	n := 0
	rapid.Check(t, func(rt *rapid.T) {
		n++
		theme, slice := "feature/t"+strconv.Itoa(n), "feature/t"+strconv.Itoa(n)+"-s1"
		themeDir, sliceDir := filepath.Join(t.TempDir(), "theme"), filepath.Join(t.TempDir(), "slice")
		if err := g.Prepare(ctx, themeDir, theme); err != nil {
			rt.Fatal(err)
		}
		sh(t, project, "branch", slice, theme)
		if err := g.Prepare(ctx, sliceDir, slice); err != nil {
			rt.Fatal(err)
		}
		write(t, sliceDir, "a.txt", "スライスの変更\n")
		write(t, sliceDir, "b.txt", "スライスの新しいファイル\n")
		sh(t, sliceDir, "add", "-A")
		sh(t, sliceDir, "commit", "-q", "-m", "スライス")
		if rapid.Bool().Draw(rt, "途中の取り込み") {
			sh(t, project, "branch", theme+"-other", theme)
			other := filepath.Join(t.TempDir(), "other")
			sh(t, project, "worktree", "add", "-q", other, theme+"-other")
			write(t, other, "c.txt", "ほかの変更\n")
			sh(t, other, "add", "-A")
			sh(t, other, "commit", "-q", "-m", "ほか")
			write(t, themeDir, "c.txt", "テーマの変更\n")
			sh(t, themeDir, "add", "-A")
			sh(t, themeDir, "commit", "-q", "-m", "テーマ")
			if exec.Command("git", "-C", themeDir, "merge", "--no-edit", theme+"-other").Run() == nil {
				rt.Fatal("ぶつかる取り込みが通った")
			}
		}
		before := sh(t, project, "for-each-ref", "refs/loop-leftovers/")
		dirty := rapid.Bool().Draw(rt, "未コミットの差分")
		if dirty {
			write(t, themeDir, "b.txt", "落ちたエージェントの書きかけ\n")
		}
		if rapid.Bool().Draw(rt, "index のロック") {
			write(t, sh(t, themeDir, "rev-parse", "--absolute-git-dir"), "index.lock", "")
		}
		if rapid.Bool().Draw(rt, "次の試行がテーマの用意から始まる") {
			if err := g.Prepare(ctx, themeDir, theme); err != nil {
				rt.Fatalf("用意が残りで止まった: %v", err)
			}
		}
		conflicts, err := g.MergeInto(ctx, themeDir, slice)
		if err != nil || len(conflicts) != 0 {
			rt.Fatalf("取り込みが残りで止まった: %v %v", err, conflicts)
		}
		if exec.Command("git", "-C", themeDir, "merge-base", "--is-ancestor", slice, "HEAD").Run() != nil {
			rt.Fatal("スライスがテーマのブランチに入っていない")
		}
		if dirty && sh(t, project, "for-each-ref", "refs/loop-leftovers/") == before {
			rt.Fatal("書きかけの差分を控えずに消した")
		}
		if raw, err := os.ReadFile(filepath.Join(project, "human.txt")); err != nil || string(raw) != "人の手元の変更\n" {
			rt.Fatalf("人の main の作業の場所に触った: %v", err)
		}
	})
}

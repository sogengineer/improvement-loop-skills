//declscope:core

package worktree

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestLocksLeftInTheOwnWorktreeDoNotBlockTheNextMerge(t *testing.T) {
	for _, name := range []string{"index.lock", "HEAD.lock", "ORIG_HEAD.lock", "AUTO_MERGE.lock"} {
		for _, preparedFirst := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s/用意し直す=%v", name, preparedFirst), func(t *testing.T) {
				ctx := context.Background()
				project, theme := repo(t), filepath.Join(t.TempDir(), "theme")
				g := NewWorktree(project, "main")
				if err := g.Prepare(ctx, theme, "feature/t"); err != nil {
					t.Fatal(err)
				}
				for dir, file := range map[string]string{theme: "own.txt", project: "other.txt"} {
					write(t, dir, file, file+"\n")
					sh(t, dir, "add", "-A")
					sh(t, dir, "commit", "-q", "-m", file)
				}
				own := sh(t, theme, "rev-parse", "--absolute-git-dir")
				write(t, own, name, "")
				if preparedFirst {
					if err := g.Prepare(ctx, theme, "feature/t"); err != nil {
						t.Fatalf("%s が残ると、作業の場所を用意できない: %v", name, err)
					}
				}
				if left, err := g.MergeInto(ctx, theme, "main", "main を取り込んだ"); err != nil || len(left) != 0 {
					t.Fatalf("%s が残ると、取り込めない: %v %v", name, left, err)
				}
				for _, file := range []string{"own.txt", "other.txt"} {
					if _, err := os.Stat(filepath.Join(theme, file)); err != nil {
						t.Errorf("取り込んだ後の作業の場所に %s が無い: %v", file, err)
					}
				}
				if _, err := os.Stat(filepath.Join(own, name)); err == nil {
					t.Errorf("%s が残っている", name)
				}
			})
		}
	}
}

func TestLocksOutsideTheOwnWorktreeAreLeft(t *testing.T) {
	ctx := context.Background()
	project, dirs := repo(t), t.TempDir()
	theme, slice := filepath.Join(dirs, "theme"), filepath.Join(dirs, "slice")
	g := NewWorktree(project, "main")
	for dir, branch := range map[string]string{theme: "feature/t", slice: "feature/t--s1"} {
		if err := g.Prepare(ctx, dir, branch); err != nil {
			t.Fatal(err)
		}
	}
	shared, own, other := filepath.Join(project, ".git"), sh(t, theme, "rev-parse", "--absolute-git-dir"), sh(t, slice, "rev-parse", "--absolute-git-dir")
	kept := []string{
		filepath.Join(own, "loop-settle.lock"), filepath.Join(own, "unknown.lock"),
		filepath.Join(other, "index.lock"), filepath.Join(other, "HEAD.lock"),
		filepath.Join(shared, "index.lock"), filepath.Join(shared, "HEAD.lock"), filepath.Join(shared, "packed-refs.lock"),
		filepath.Join(shared, "improvement-loop-settings.lock"), filepath.Join(shared, "refs", "heads", "feature", "t.lock"),
	}
	for _, path := range kept {
		write(t, filepath.Dir(path), filepath.Base(path), "")
	}
	if err := g.Prepare(ctx, theme, "feature/t"); err != nil {
		t.Fatal(err)
	}
	for _, path := range kept {
		if _, err := os.Stat(path); err != nil {
			t.Errorf("自分の作業の場所で git が残す物でないロックを消した: %v", err)
		}
	}
}

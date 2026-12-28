//declscope:core

package worktree

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func TestMergedTreeMeasuresWhatASliceBringsAcrossAttempts(t *testing.T) {
	ctx := context.Background()
	project := repo(t)
	g := NewWorktree(project, "main")
	theme, slice := filepath.Join(t.TempDir(), "theme"), filepath.Join(t.TempDir(), "slice")
	if err := g.Prepare(ctx, theme, "feature/t"); err != nil {
		t.Fatal(err)
	}
	write(t, theme, "t.txt", "theme\n")
	sh(t, theme, "add", ".")
	sh(t, theme, "commit", "-q", "-m", "theme")
	write(t, project, "m.txt", "main\n")
	sh(t, project, "add", ".")
	sh(t, project, "commit", "-q", "-m", "main moved")
	if err := g.Prepare(ctx, slice, "feature/t-s"); err != nil {
		t.Fatal(err)
	}
	for _, from := range []string{"main", "feature/t"} {
		if c, err := g.MergeInto(ctx, slice, from); err != nil || len(c) > 0 {
			t.Fatalf("取り込み %s: %v %v", from, c, err)
		}
	}
	for _, f := range []string{"b.txt", "a2.txt"} {
		write(t, slice, f, "slice\n")
		sh(t, slice, "add", ".")
		sh(t, slice, "commit", "-q", "-m", f)
	}
	base, err := g.MergedTree(ctx, slice, "feature/t", "main")
	if err != nil {
		t.Fatal(err)
	}
	files, err := g.ChangedSince(slice, base)
	if err != nil || strings.Join(files, ",") != "a2.txt,b.txt" {
		t.Fatalf("持ち込む物 %v %v", files, err)
	}
	write(t, project, "t.txt", "main side\n")
	sh(t, project, "add", ".")
	sh(t, project, "commit", "-q", "-m", "conflict")
	if tree, err := g.MergedTree(ctx, slice, "feature/t", "main"); err != nil || tree == "" {
		t.Fatalf("衝突しても木を作る: %q %v", tree, err)
	}
}

func TestExistsResolvesEvidenceFromTheWorktree(t *testing.T) {
	g, cwd := NewWorktree("", "main"), t.TempDir()
	write(t, cwd, "shot.png", "x")
	if !g.Exists(cwd, "shot.png") || !g.Exists("/elsewhere", filepath.Join(cwd, "shot.png")) || g.Exists(cwd, "missing.png") {
		t.Fatal("証拠の場所の引き方が違う")
	}
}

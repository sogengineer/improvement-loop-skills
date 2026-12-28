//declscope:core

package worktree

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func sh(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func repo(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(home, "none"))
	t.Setenv("GIT_AUTHOR_NAME", "t")
	t.Setenv("GIT_AUTHOR_EMAIL", "t@example.com")
	t.Setenv("GIT_COMMITTER_NAME", "t")
	t.Setenv("GIT_COMMITTER_EMAIL", "t@example.com")
	dir := filepath.Join(t.TempDir(), "project")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	sh(t, dir, "init", "-q", "-b", "main")
	write(t, dir, "a.txt", "one\n")
	sh(t, dir, "add", ".")
	sh(t, dir, "commit", "-q", "-m", "first")
	return dir
}

func write(t *testing.T, dir, name, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestPrepareIsIdempotentAndRefusesAnotherBranch(t *testing.T) {
	project := repo(t)
	g := NewWorktree(project, "main")
	cwd := filepath.Join(t.TempDir(), "wt")
	for i := 0; i < 2; i++ {
		if err := g.Prepare(context.Background(), cwd, "feature/x"); err != nil {
			t.Fatalf("Prepare %d: %v", i, err)
		}
	}
	if sh(t, cwd, "symbolic-ref", "--short", "HEAD") != "feature/x" {
		t.Fatal("ブランチが違う")
	}
	if err := g.Prepare(context.Background(), cwd, "feature/y"); err == nil {
		t.Fatal("別のブランチの作業の場所を黙って使った")
	}
}

func TestPrepareReusesAnExistingBranchAfterTheWorktreeIsGone(t *testing.T) {
	project := repo(t)
	g := NewWorktree(project, "main")
	cwd := filepath.Join(t.TempDir(), "wt")
	if err := g.Prepare(context.Background(), cwd, "feature/x"); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(cwd); err != nil {
		t.Fatal(err)
	}
	if err := g.Prepare(context.Background(), cwd, "feature/x"); err != nil {
		t.Fatalf("消えた作業の場所を作り直せない: %v", err)
	}
}

func TestMergeIntoSkipsWhatIsAlreadyMergedAndAbortsConflicts(t *testing.T) {
	project := repo(t)
	g := NewWorktree(project, "main")
	cwd := filepath.Join(t.TempDir(), "wt")
	ctx := context.Background()
	if err := g.Prepare(ctx, cwd, "feature/x"); err != nil {
		t.Fatal(err)
	}
	write(t, cwd, "a.txt", "theirs\n")
	sh(t, cwd, "commit", "-q", "-am", "x")
	write(t, project, "b.txt", "b\n")
	sh(t, project, "add", ".")
	sh(t, project, "commit", "-q", "-m", "main moves")
	for i := 0; i < 2; i++ {
		c, err := g.MergeInto(ctx, cwd, "main")
		if err != nil || len(c) != 0 {
			t.Fatalf("取り込み %d: %v %v", i, c, err)
		}
	}
	head := sh(t, cwd, "rev-parse", "HEAD")
	if _, err := g.MergeInto(ctx, cwd, "main"); err != nil || sh(t, cwd, "rev-parse", "HEAD") != head {
		t.Fatal("取り込み済みなのに先頭が動いた")
	}
	write(t, project, "a.txt", "ours\n")
	sh(t, project, "commit", "-q", "-am", "conflict")
	c, err := g.MergeInto(ctx, cwd, "main")
	if err != nil || len(c) != 1 || c[0] != "a.txt" {
		t.Fatalf("衝突 %v %v", c, err)
	}
	if sh(t, cwd, "status", "--porcelain") != "" {
		t.Fatal("衝突の後に作業の場所が汚れている")
	}
}

func TestFactsSinceStartAndWhere(t *testing.T) {
	project := repo(t)
	g := NewWorktree(project, "main")
	cwd := filepath.Join(t.TempDir(), "wt")
	if err := g.Prepare(context.Background(), cwd, "feature/x"); err != nil {
		t.Fatal(err)
	}
	start, err := g.Head(cwd)
	if err != nil {
		t.Fatal(err)
	}
	write(t, cwd, "c.txt", "c\n")
	sh(t, cwd, "add", ".")
	sh(t, cwd, "commit", "-q", "-m", "c")
	commits, err := g.CommitsSince(context.Background(), cwd, start)
	if err != nil {
		t.Fatal(err)
	}
	files, err := g.ChangedSince(cwd, start)
	if err != nil {
		t.Fatal(err)
	}
	tree, err := g.Tree(cwd)
	if err != nil {
		t.Fatal(err)
	}
	if len(commits) != 1 || len(files) != 1 || files[0] != "c.txt" || len(tree) < 7 {
		t.Fatalf("%v %v %q", commits, files, tree)
	}
	where, err := g.Where(project, "feature/x")
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := filepath.EvalSymlinks(cwd)
	if err != nil {
		t.Fatal(err)
	}
	got, err := filepath.EvalSymlinks(where)
	if err != nil || got != resolved {
		t.Fatalf("Where %q %v (want %q)", where, err, resolved)
	}
	if _, err := g.Where(project, "feature/none"); err == nil {
		t.Fatal("無いブランチの場所を返した")
	}
}

func TestMainlineFetchesOriginWithoutMovingTheLocalMain(t *testing.T) {
	upstream := repo(t)
	local := filepath.Join(t.TempDir(), "local")
	sh(t, upstream, "clone", "-q", upstream, local)
	alone := NewMainline(upstream, "main", 10*time.Second)
	if err := alone.Fetch(context.Background()); err != nil || alone.Ref(context.Background()) != "main" {
		t.Fatalf("origin の無いリポジトリで取りに行った: %v %s", err, alone.Ref(context.Background()))
	}
	before := sh(t, local, "rev-parse", "main")
	write(t, upstream, "b.txt", "two\n")
	sh(t, upstream, "add", ".")
	sh(t, upstream, "commit", "-q", "-m", "merged on GitHub")
	m := NewMainline(local, "main", 10*time.Second)
	if err := m.Fetch(context.Background()); err != nil {
		t.Fatal(err)
	}
	head, err := m.Head()
	if err != nil || head != sh(t, upstream, "rev-parse", "main") {
		t.Fatalf("origin の main を見ていない: %s %v", head, err)
	}
	if sh(t, local, "rev-parse", "main") != before {
		t.Fatal("手元の main を進めた")
	}
}

func TestKeepStartHoldsTheFirstStartAndCommitsSinceSkipsTakenInMain(t *testing.T) {
	project := repo(t)
	g := NewWorktree(project, "main")
	cwd := filepath.Join(t.TempDir(), "wt")
	if err := g.Prepare(context.Background(), cwd, "feature/x"); err != nil {
		t.Fatal(err)
	}
	first := sh(t, cwd, "rev-parse", "HEAD")
	write(t, cwd, "c.txt", "c\n")
	sh(t, cwd, "add", ".")
	sh(t, cwd, "commit", "-q", "-m", "c")
	write(t, project, "m.txt", "m\n")
	sh(t, project, "add", ".")
	sh(t, project, "commit", "-q", "-m", "m")
	sh(t, cwd, "merge", "-q", "--no-edit", "main")
	for _, rev := range []string{first, sh(t, cwd, "rev-parse", "HEAD")} {
		if kept, err := g.KeepStart(cwd, "lane-1", rev); err != nil || kept != first {
			t.Fatalf("KeepStart %q %v（欲しいのは %q）", kept, err, first)
		}
	}
	commits, err := g.CommitsSince(context.Background(), cwd, first, "main")
	if err != nil || len(commits) != 2 || commits[0] != sh(t, cwd, "rev-parse", "HEAD^1") {
		t.Fatalf("数えたコミット %v %v（欲しいのは c と取り込みの2つ）", commits, err)
	}
	if taken, err := g.TakenIn(context.Background(), cwd, first); err != nil || len(taken) != 0 {
		t.Fatalf("エンジンの物でない取り込みを返した: %v %v", taken, err)
	}
}

func TestTakenSeesLocalAndUnfetchedOriginBranches(t *testing.T) {
	upstream := repo(t)
	local := filepath.Join(t.TempDir(), "local")
	sh(t, upstream, "clone", "-q", upstream, local)
	sh(t, upstream, "branch", "feature/on-origin")
	sh(t, local, "branch", "feature/on-local")
	g := NewWorktree(local, "main")
	for branch, want := range map[string][2]bool{"feature/on-local": {true, false}, "feature/on-origin": {false, true}, "feature/none": {false, false}} {
		here, there, err := g.Taken(context.Background(), local, branch)
		if err != nil || [2]bool{here, there} != want {
			t.Fatalf("%s: %v %v %v", branch, here, there, err)
		}
	}
	sh(t, local, "remote", "set-url", "origin", filepath.Join(upstream, "gone"))
	if _, _, err := g.Taken(context.Background(), local, "feature/none"); err == nil {
		t.Fatal("聞けないのに無いと返した")
	}
}

// WHY: 取り込みのコミットの文は PR に並ぶので、ブランチ名の入る git の既定の文にしない
func TestMergeIntoWritesTheGivenMessage(t *testing.T) {
	project := repo(t)
	g := NewWorktree(project, "main")
	cwd := filepath.Join(t.TempDir(), "wt")
	if err := g.Prepare(context.Background(), cwd, "feature/x"); err != nil {
		t.Fatal(err)
	}
	write(t, cwd, "c.txt", "c\n")
	sh(t, cwd, "add", ".")
	sh(t, cwd, "commit", "-q", "-m", "c")
	write(t, project, "b.txt", "b\n")
	sh(t, project, "add", ".")
	sh(t, project, "commit", "-q", "-m", "m")
	if _, err := g.MergeInto(context.Background(), cwd, "main", "main を取り込んだ"); err != nil {
		t.Fatal(err)
	}
	if got := sh(t, cwd, "log", "-1", "--format=%s"); got != "main を取り込んだ" {
		t.Fatalf("文 %q", got)
	}
	if taken, err := g.TakenIn(context.Background(), cwd, "main~1"); err != nil || len(taken) != 1 || taken[0] != sh(t, cwd, "rev-parse", "HEAD") {
		t.Fatalf("エンジンの取り込み %v %v（欲しいのは先頭の1つ）", taken, err)
	}
}

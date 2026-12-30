//declscope:core

// WHY: 起こし直すと同じ操作をもう一度呼ぶので、作る・取り込む前に済んでいるかを git に聞く
package worktree

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/platform/infrastructure/bounded"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/oslock"
)

// WHY: 変えると、変える前に作った取り込みのコミットを、エージェントのコミットと数える
const engineMerge = "Loop-Engine-Merge: true"

type git struct {
	project  string
	base     string
	language message.Language
}

// WHY: 標準エラーの字は、包みが落ちたときに記録の理由になる
func NewWorktree(project, base string, language ...message.Language) wrap.WorktreePort {
	return &git{project: project, base: base, language: append(language, message.Japanese)[0]}
}

func (g *git) run(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := bounded.Command(ctx, "git", append([]string{"-C", dir}, args...)...)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); err != nil {
		return strings.TrimSpace(out.String()), message.Errorf("git %s: %w: %s", "git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(errOut.String()))
	}
	return strings.TrimSpace(out.String()), nil
}

func lines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

func (g *git) Prepare(ctx context.Context, cwd, branch string, from ...string) error {
	if _, err := os.Stat(filepath.Join(cwd, ".git")); err == nil {
		current, err := g.run(ctx, cwd, "symbolic-ref", "--short", "HEAD")
		if err != nil {
			return err
		}
		if current != branch {
			return message.Errorf("作業の場所 %s はブランチ %s にある（%s ではない）", "The workspace %s is on branch %s (not %s)", cwd, current, branch)
		}
		return g.settled(ctx, cwd, func() error { return nil })
	}
	if _, err := g.run(ctx, g.project, "worktree", "prune"); err != nil {
		return err
	}
	if _, err := g.run(ctx, g.project, "show-ref", "--verify", "--quiet", "refs/heads/"+branch); err == nil {
		_, err := g.run(ctx, g.project, "worktree", "add", cwd, branch)
		return err
	}
	_, err := g.run(ctx, g.project, "worktree", "add", "-b", branch, cwd, append(from, g.base)[0])
	return err
}

func (g *git) Where(cwd, branch string) (string, error) {
	out, err := g.run(context.Background(), cwd, "worktree", "list", "--porcelain")
	if err != nil {
		return "", err
	}
	var path string
	for _, l := range lines(out) {
		switch {
		case strings.HasPrefix(l, "worktree "):
			path = strings.TrimPrefix(l, "worktree ")
		case l == "branch refs/heads/"+branch:
			return path, nil
		}
	}
	return "", message.Errorf("ブランチ %s の作業の場所が無い", "There is no workspace for branch %s", branch)
}

func (g *git) Head(cwd string) (string, error) {
	return g.run(context.Background(), cwd, "rev-parse", "HEAD")
}

func (g *git) Contains(cwd, rev string) bool {
	_, err := g.run(context.Background(), cwd, "merge-base", "--is-ancestor", rev, "HEAD")
	return err == nil
}

func (g *git) Rev(cwd, ref string) (string, error) {
	return g.run(context.Background(), cwd, "rev-parse", ref)
}

func (g *git) Taken(ctx context.Context, cwd, branch string) (bool, bool, error) {
	local, err := g.run(ctx, cwd, "for-each-ref", "refs/heads/"+branch)
	if err != nil {
		return false, false, err
	}
	remote, err := g.run(ctx, cwd, "ls-remote", "--heads", "origin", "refs/heads/"+branch)
	return local != "", remote != "", err
}

// WHY: 追跡の参照だけを見ると取っていないブランチを見落とすので、origin に直に聞く
func (g *git) Fetched(ctx context.Context, cwd, branch string) (string, error) {
	out, err := g.run(ctx, cwd, "ls-remote", "--heads", "origin", "refs/heads/"+branch)
	if err != nil || out == "" {
		return "", err
	}
	head, _, _ := strings.Cut(out, "\t")
	_, err = g.run(ctx, cwd, "fetch", "--quiet", "--no-tags", "origin", "refs/heads/"+branch)
	return head, err
}

func (g *git) Tree(cwd string) (string, error) {
	return g.run(context.Background(), cwd, "rev-parse", "HEAD^{tree}")
}

func (g *git) Ahead(ctx context.Context, cwd, start string, exclude ...string) ([]string, error) {
	out, err := g.run(ctx, cwd, append([]string{"rev-list", "--reverse", start + "..HEAD", "--not"}, exclude...)...)
	return lines(out), err
}

// WHY: 動くブランチの先頭を引いて数えると、取り込んだ直後に落ちたとき、済んだコミットが0件になる
func (g *git) CommitsSince(ctx context.Context, cwd, start string, exclude ...string) ([]string, error) {
	return g.Ahead(ctx, cwd, start, append([]string{"--first-parent"}, exclude...)...)
}

// WHY: 取り込みの後に別に控えると、間で落ちたとき、取り込みをエージェントのコミットと数える
func (g *git) TakenIn(ctx context.Context, cwd, start string) ([]string, error) {
	return g.Ahead(ctx, cwd, start, "--grep=^"+engineMerge+"$")
}

// WHY: 無いときだけ作らないと、起こし直しで数え始める所が進み、前の試行のコミットを数え落とす
func (g *git) KeepStart(cwd, name, rev string) (string, error) {
	_, _ = g.run(context.Background(), cwd, "update-ref", "refs/loop-start/"+name, rev, "") // WHY: 断られても下の読みで決まる
	return g.run(context.Background(), cwd, "rev-parse", "refs/loop-start/"+name)
}

func (g *git) ChangedSince(cwd, start string) ([]string, error) {
	out, err := g.run(context.Background(), cwd, "diff", "--name-only", start, "HEAD")
	return lines(out), err
}

// WHY: 衝突した取り込みを取り消さないと作業の場所が汚れ、起こし直しで同じ結果にならない
func (g *git) MergeInto(ctx context.Context, cwd, from string, message ...string) (conflicts []string, err error) {
	err = g.settled(ctx, cwd, func() error { conflicts, err = g.merge(ctx, cwd, from, "--ff", message); return err })
	return conflicts, err
}

// WHY: 早送りすると、スライスの列がテーマの列に置き換わり、自分のコミットだけを数えられない
func (g *git) MergeApart(ctx context.Context, cwd, from, message string) (conflicts []string, err error) {
	err = g.settled(ctx, cwd, func() error { conflicts, err = g.merge(ctx, cwd, from, "--no-ff", []string{message}); return err })
	return conflicts, err
}

func (g *git) merge(ctx context.Context, cwd, from, ff string, message []string) ([]string, error) {
	if _, err := g.run(ctx, cwd, "merge-base", "--is-ancestor", from, "HEAD"); err == nil {
		return nil, nil
	}
	args := []string{"merge", "--no-edit", ff}
	for _, m := range append(message, engineMerge) {
		args = append(args, "-m", m)
	}
	_, mergeErr := g.run(ctx, cwd, append(args, from)...)
	if mergeErr == nil {
		return nil, nil
	}
	out, err := g.run(ctx, cwd, "diff", "--name-only", "--diff-filter=U")
	if err != nil || out == "" {
		return nil, mergeErr
	}
	if _, err := g.run(ctx, cwd, "merge", "--abort"); err != nil {
		return nil, err
	}
	return lines(out), nil
}

// WHY: 作業の場所の OS のロックなしで片付けると、生きている組の index のロックや取り込みを壊す
func (g *git) settled(ctx context.Context, cwd string, then func() error) error {
	dir, err := g.run(ctx, cwd, "rev-parse", "--absolute-git-dir")
	if err != nil {
		return err
	}
	lock, err := oslock.Hold(filepath.Join(dir, "loop-settle.lock"))
	if err != nil {
		return err
	}
	defer func() { _ = lock.Close() }() // WHY: 閉じればロックが外れる。閉じる誤りで結果は変わらない
	for _, name := range []string{"index.lock", "HEAD.lock", "ORIG_HEAD.lock", "AUTO_MERGE.lock"} {
		_ = os.Remove(filepath.Join(dir, name)) // WHY: *.lock をまとめて消すと、git の物でない使用中のロックまで消す
	}
	if _, err := os.Stat(filepath.Join(dir, "MERGE_HEAD")); err == nil {
		_, _ = g.run(ctx, cwd, "merge", "--abort") // WHY: 取り消せなくても、残りは次の差分の控えで片付く
	}
	if dirty, err := g.run(ctx, cwd, "status", "--porcelain"); err != nil {
		return err
	} else if dirty == "" {
		return then()
	}
	if _, err := g.run(ctx, cwd, "add", "-A"); err != nil {
		return err
	}
	saved, err := g.run(ctx, cwd, "stash", "create", "前の試行の残り")
	if err != nil {
		return err
	}
	if saved == "" {
		return then()
	}
	if _, err := g.run(ctx, cwd, "update-ref", "refs/loop-leftovers/"+saved, saved); err != nil {
		return err
	}
	if _, err := g.run(ctx, cwd, "reset", "-q", "--hard"); err != nil {
		return err
	}
	_, _ = fmt.Fprintln(os.Stderr, message.New("前の試行の残りを refs/loop-leftovers/%s に控えて片付けた（%s）",
		"Saved what the previous attempt left in refs/loop-leftovers/%s and cleaned it up (%s)", saved, cwd).In(g.language)) // WHY: 書けなくても片付けは済んでいる
	return then()
}

// WHY: 衝突（終了コード1）でも、衝突の印を入れた木が1行目に出る。それ以外の終わりは誤り
func (g *git) MergedTree(ctx context.Context, cwd, a, b string) (string, error) {
	out, err := g.run(ctx, cwd, "merge-tree", "--write-tree", "--no-messages", a, b)
	var exit *exec.ExitError
	if err != nil && (!errors.As(err, &exit) || exit.ExitCode() != 1) {
		return "", err
	}
	return strings.SplitN(out, "\n", 2)[0], nil
}

func (g *git) Committed(cwd, path string) bool {
	_, err := g.run(context.Background(), cwd, "cat-file", "-e", "HEAD:"+path)
	return err == nil
}

func (g *git) Exists(cwd, path string) bool {
	if !filepath.IsAbs(path) {
		path = filepath.Join(cwd, path)
	}
	_, err := os.Stat(path)
	return err == nil
}

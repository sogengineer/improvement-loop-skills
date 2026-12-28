//declscope:core

package check

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
)

// WHY: エージェントの書いた試験のファイルと名は、コマンドの字に埋めずシェルの変数で渡す（名をコマンドとして読ませない）
const (
	guardFileSlot = "<file>"
	guardNameSlot = "<name>"
	guardFileEnv  = "LOOP_GUARD_FILE"
	guardNameEnv  = "LOOP_GUARD_NAME"
)

func (c *checks) Guard(ctx context.Context, commit, over string, g result.Guard) (bool, error) {
	return c.guardRun(ctx, "harness.guard-test-command", c.cmds.Guard, commit, over, []string{g.File}, []string{g.File}, g.Name, "")
}

// WHY: 重ねる範囲をエージェントの書くファイルで決めると、直しのコードまで重なり見つけない規則が通る
func (c *checks) Lint(ctx context.Context, commit, over string, l result.Lint) (bool, error) {
	return c.guardRun(ctx, "harness.guard-lint-command・harness.guard-lint-paths", c.cmds.Lint, commit, over, c.cmds.LintPaths, l.Files, l.Rule, l.Rule)
}

// WHY: 場所が根や展開の外を指せると、重ねる前の削除が展開の全体や外のファイルに及ぶ
func (c *checks) guardRun(ctx context.Context, key, command, commit, over string, places, files []string, name, mark string) (bool, error) {
	if strings.TrimSpace(command) == "" || len(places) == 0 {
		return false, errors.New("設定に " + key + " が無い")
	}
	under := func(f string) bool {
		return slices.ContainsFunc(places, func(p string) bool { return strings.HasPrefix(filepath.Clean(f)+"/", filepath.Clean(p)+"/") })
	}
	if len(files) == 0 || slices.ContainsFunc(places, func(p string) bool { return !filepath.IsLocal(p) || filepath.Clean(p) == "." }) ||
		slices.ContainsFunc(files, func(f string) bool { return !under(f) }) || strings.TrimSpace(name) == "" {
		return false, fmt.Errorf("ガードのファイル %q は場所 %q の下（リポジトリの中の相対の場所）、名は空でなくする", files, places)
	}
	tmp, err := c.unpack(ctx, commit)
	if err != nil {
		return false, err
	}
	defer func() { _ = os.RemoveAll(tmp) }() // WHY: 一時の展開。消せなくても結果は変わらない
	if err := c.overlay(ctx, tmp, over, places, files, name); err != nil {
		return false, err
	}
	var code []string
	if mark != "" && commit != over {
		if code, err = c.reverted(ctx, commit, over, places); err != nil {
			return false, err
		}
	}
	cmd, out, errOut := c.command(ctx, tmp, []string{"/bin/sh", "-c", strings.NewReplacer(guardFileSlot, `"$`+guardFileEnv+`"`, guardNameSlot, `"$`+guardNameEnv+`"`).Replace(command)})
	cmd.Env = append(append([]string(nil), c.env...), guardFileEnv+"="+files[0], guardNameEnv+"="+name)
	passed, _, err := c.timed(cmd, "ガードを回せない", func(exit int) error { return guardFailed(exit, out.String()+errOut.String(), mark, code) })
	return passed, err
}

// WHY: 終了コードだけで数えると、規則を読み込めずに落ちたのを、規則が見つけたと数える
func guardFailed(exit int, out, mark string, code []string) error {
	if strings.Contains(out, mark) && (code == nil || slices.ContainsFunc(code, func(f string) bool { return strings.Contains(out, f) })) {
		return nil
	}
	return fmt.Errorf("規則 %s の名と、直す前の中身に戻ったコードのファイル %q を出さずに落ちた（終了コード %d）", mark, code, exit)
}

func (c *checks) reverted(ctx context.Context, commit, over string, places []string) ([]string, error) {
	excludes := make([]string, len(places))
	for i, p := range places {
		excludes[i] = ":(exclude)" + p
	}
	cmd, out, errOut := c.command(ctx, c.cmds.Project, append([]string{"git", "diff", "--name-only", "-z", "--no-renames", "--diff-filter=M", commit, over, "--", "."}, excludes...))
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("直しが変えたファイルを読めない: %w: %s", err, strings.TrimSpace(errOut.String()))
	}
	if out.Len() == 0 {
		return nil, errors.New("直しが lint の場所の外で、直す前からあるファイルを変えていない（規則が直す前の中身で見つける物が無い）")
	}
	return strings.Split(strings.TrimRight(out.String(), "\x00"), "\x00"), nil
}

// WHY: 場所を置き替えずに直す前の中身で回すと、ガードが無くて落ちたのを直す前の落ちと数える
func (c *checks) overlay(ctx context.Context, tmp, over string, places, files []string, name string) error {
	for _, p := range places {
		_ = os.RemoveAll(filepath.Join(tmp, p)) // WHY: 消せなかった物も、下の展開が直した後の物で上書きする（直しで消した規則だけが残りうる）
	}
	if err := c.extract(ctx, over, tmp, places...); err != nil {
		return fmt.Errorf("ガードのファイルが直した後のコミットに無い: %w", err)
	}
	for _, f := range files {
		if text, err := os.ReadFile(filepath.Join(tmp, f)); err != nil || strings.Contains(string(text), name) {
			return err
		}
	}
	return fmt.Errorf("ガードの名 %s がファイル %q に無い", name, files)
}

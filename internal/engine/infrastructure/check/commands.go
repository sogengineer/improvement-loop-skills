//declscope:core

package check

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/platform/infrastructure/bounded"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

// WHY: 設定はループを始めたときの写しで変わらないので、組の名だけで同じコマンドが通ったと言える
const (
	CommandName    = "check-command"
	BuildName      = "build-command"
	PrePublishName = "pre-pr-check-command"
	BaselineName   = "baseline-check"
	PrepareName    = "prepare-command"
)

const tableRel = "tools/check-plan.json"

// WHY: 事前点検で断らないと、包みが結果を書けず「返答なし」を繰り返す
var ErrNoWay = message.Errorf("検査の決め方が無い（対象のリポジトリに %s を置くか、設定の check-command を書く）",
	"There is no way to choose checks (put %s in the target repository, or set check-command)", tableRel)

type Commands struct {
	Check, Build, PrePublish, Guard, Lint, Project, MainRef, Prepare string
	Baseline                                                         bool
	LintPaths                                                        []string
}

func HasTable(project string) bool {
	_, err := os.Stat(filepath.Join(project, tableRel))
	return err == nil
}

func Ready(project, command string) error {
	if HasTable(project) || strings.TrimSpace(command) != "" {
		return nil
	}
	return ErrNoWay
}

func NewChecks(plan, run, env []string, now func() domain.Instant, cmds Commands) wrap.CheckPort {
	return &checks{plan: plan, run: run, env: env, now: now, cmds: cmds}
}

func (c *checks) named(name string) (string, bool) {
	switch name {
	case CommandName:
		return c.cmds.Check, strings.TrimSpace(c.cmds.Check) != ""
	case BuildName:
		return c.cmds.Build, strings.TrimSpace(c.cmds.Build) != ""
	case PrePublishName:
		return c.cmds.PrePublish, strings.TrimSpace(c.cmds.PrePublish) != ""
	case BaselineName:
		return c.cmds.Check, c.cmds.Baseline && strings.TrimSpace(c.cmds.Check) != ""
	case PrepareName:
		return c.cmds.Prepare, strings.TrimSpace(c.cmds.Prepare) != ""
	}
	return "", false
}

// WHY: 語に分けて直に起こすと引用符の解釈が変わるので、設定のコマンドはシェルの1行で回す
func (c *checks) runCommand(ctx context.Context, cwd, name, command string) (bool, domain.Span, error) {
	dir := cwd
	if name == BaselineName {
		tmp, err := c.unpack(ctx, c.cmds.MainRef)
		if err != nil {
			return false, 0, err
		}
		defer func() { _ = os.RemoveAll(tmp) }() // WHY: 一時の展開。消せなくても検査の結果は変わらない
		dir = tmp
	}
	cmd, out, errOut := c.command(ctx, dir, []string{"/bin/sh", "-c", command})
	return c.timed(cmd, message.New("%s を回せない", "Cannot run %s", name), func(code int) error {
		return message.Errorf("%s が落ちた（終了コード %w）: %s", "%s failed (exit code %w): %s", name, wrap.CheckExitError(code), Excerpt(out.String()+"\n"+errOut.String()))
	})
}

// WHY: 作業の場所で回すと壊れた main に気づけないので、main の中身を展開して回す
func (c *checks) unpack(ctx context.Context, ref string) (string, error) {
	tmp, err := os.MkdirTemp("", "loop-baseline-")
	if err == nil {
		if err = c.extract(ctx, ref, tmp); err != nil {
			_ = os.RemoveAll(tmp) // WHY: 展開できなかった一時の場所。消せなくても返す誤りは同じ
		}
	}
	return tmp, err
}

// WHY: 実行の権限が写らない取り出し方に替えると、規則が実行できず落ちたのを見つけたと数える
func (c *checks) extract(ctx context.Context, ref, dir string, paths ...string) error {
	archive := bounded.Command(ctx, "git", append([]string{"-C", c.cmds.Project, "archive", "--format=tar", ref, "--"}, paths...)...)
	unpack := bounded.Command(ctx, "tar", "-x", "-C", dir)
	var errOut bytes.Buffer
	archive.Stderr = &errOut
	pipe, err := archive.StdoutPipe()
	if err == nil {
		unpack.Stdin = pipe
		err = unpack.Start()
	}
	if err == nil {
		err = errors.Join(archive.Run(), unpack.Wait())
	}
	if err != nil {
		return message.Errorf("%s %q を展開できない: %w: %s", "Cannot unpack %s %q: %w: %s", ref, paths, err, strings.TrimSpace(errOut.String()))
	}
	return nil
}

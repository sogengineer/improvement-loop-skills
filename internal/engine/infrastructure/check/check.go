//declscope:core

// WHY: 組の名前が選んだ id の並びで決まらないと、同じ木で通った検査を回し直す
package check

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"regexp"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/platform/infrastructure/bounded"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

const (
	planRun     = "回す"
	planJoin    = ","
	failureHead = "失敗: "
	fullRunHead = "- 判定: すべて回す（"
)

var failureExit = regexp.MustCompile(`（終了コード (\d+)）$`)

type checks struct {
	plan, run, env []string
	now            func() domain.Instant
	cmds           Commands
}

func (c *checks) command(ctx context.Context, cwd string, argv []string) (*bounded.Cmd, *bytes.Buffer, *bytes.Buffer) {
	cmd := bounded.Command(ctx, argv[0], argv[1:]...)
	cmd.Dir, cmd.Env = cwd, c.env
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	return cmd, &out, &errOut
}

func (c *checks) Plan(ctx context.Context, cwd string) ([]string, string, error) {
	if c.plan == nil {
		if _, ok := c.named(CommandName); !ok {
			return nil, "", ErrNoWay
		}
		if _, ok := c.named(BuildName); ok {
			return []string{CommandName, BuildName}, "", nil
		}
		return []string{CommandName}, "", nil
	}
	cmd, out, errOut := c.command(ctx, cwd, c.plan)
	if err := cmd.Run(); err != nil {
		return nil, "", message.Errorf("検査を選べない: %w: %s", "Cannot choose the checks: %w: %s", err, strings.TrimSpace(errOut.String()))
	}
	var ids []string
	var reason string
	for _, l := range strings.Split(out.String(), "\n") {
		if r, ok := strings.CutPrefix(strings.TrimSpace(l), fullRunHead); ok {
			reason = strings.TrimSuffix(r, "）")
		}
		cells := strings.Split(strings.TrimSpace(l), "|")
		if len(cells) < 4 || strings.TrimSpace(cells[2]) != planRun {
			continue
		}
		if name := strings.Fields(cells[1]); len(name) > 0 {
			ids = append(ids, name[0])
		}
	}
	if len(ids) == 0 {
		return nil, "", nil
	}
	return []string{strings.Join(ids, planJoin)}, reason, nil
}

// WHY: 落ちた検査の名は run の「失敗: 」の行から取るので、checkplan 側の字を変えると取れない
func (c *checks) Run(ctx context.Context, cwd, check string) (bool, domain.Span, error) {
	if command, ok := c.named(check); ok {
		return c.runCommand(ctx, cwd, check, command)
	}
	cmd, out, errOut := c.command(ctx, cwd, c.run)
	return c.timed(cmd, message.New("検査を回せない", "Cannot run the checks"), func(code int) error {
		return message.Errorf("終了コード %d: %s", "exit code %d: %s", code, failedText(out.String(), errOut.String()))
	})
}

func (c *checks) timed(cmd *bounded.Cmd, cannot message.Text, failed func(code int) error) (bool, domain.Span, error) {
	started, err := c.now(), cmd.Run()
	took := domain.Span(c.now() - started)
	var exit *exec.ExitError
	switch {
	case err == nil:
		return true, took, nil
	case errors.As(err, &exit):
		return false, took, failed(exit.ExitCode())
	}
	return false, took, message.Errorf("%s: %w", "%s: %w", cannot, err)
}

func failedLine(out, errOut string) string {
	for _, l := range strings.Split(out, "\n") {
		if name, ok := strings.CutPrefix(strings.TrimSpace(l), failureHead); ok {
			return name + "\n" + Excerpt(out+"\n"+errOut)
		}
	}
	return Excerpt(out + "\n" + errOut)
}

// WHY: 失敗の行より後ろは checkplan の日本語の表なので、英語では行より前の道具の出力だけを抜き出す
func failedText(out, errOut string) message.Text {
	ja, en := failedLine(out, errOut), Excerpt(out+"\n"+errOut)
	lines := strings.Split(out, "\n")
	for i, l := range lines {
		if name, ok := strings.CutPrefix(strings.TrimSpace(l), failureHead); ok {
			name = failureExit.ReplaceAllString(name, " (exit code $1)")
			en = name + "\n" + Excerpt(strings.Join(lines[:i], "\n")+"\n"+errOut)
			break
		}
	}
	return message.Rendered(ja, en)
}

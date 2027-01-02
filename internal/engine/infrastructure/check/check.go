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

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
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

var (
	failureExit = regexp.MustCompile(`（終了コード (\d+)）$`)
	ownWords    = regexp.MustCompile(`[\p{Hiragana}\p{Katakana}\p{Han}]`)
)

type checks struct {
	plan, run, env []string
	now            func() domain.Instant
	cmds           Commands
}

func (c *checks) command(ctx context.Context, cwd string, argv []string) (*bounded.Cmd, *bytes.Buffer, *bytes.Buffer) {
	cmd := bounded.Command(ctx, argv[0], argv[1:]...)
	cmd.Dir, cmd.Env = cwd, c.env
	out, errOut := capture(cmd)
	return cmd, out, errOut
}

func capture(cmd *bounded.Cmd) (*bytes.Buffer, *bytes.Buffer) {
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	return &out, &errOut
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
	if check == WholeName && c.cmds.Whole.Command != "" {
		return c.runWhole(ctx, cwd)
	}
	if command, ok := c.named(check); ok {
		return c.runCommand(ctx, cwd, check, command)
	}
	cmd, out, errOut := c.command(ctx, cwd, c.run)
	return c.timed(cmd, message.New("検査を回せない", "Cannot run the checks"), func(code int) error {
		c.keep(check, out.String()+"\n"+errOut.String())
		return message.Errorf("終了コード %w: %s", "exit code %w: %s", wrap.CheckExitError(code), failedText(out.String(), errOut.String()))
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

// WHY: checkplan は日本語の表を前後に出すので、英語では落ちた検査の道具の出力だけを抜き出す
func failedText(out, errOut string) message.Text {
	if list, ok := failureList(out); ok {
		return list
	}
	ja, en := failedLine(out, errOut), Excerpt(out+"\n"+errOut)
	lines := strings.Split(out, "\n")
	for i, l := range lines {
		if name, ok := strings.CutPrefix(strings.TrimSpace(l), failureHead); ok {
			id := failureExit.ReplaceAllString(name, "")
			name = failureExit.ReplaceAllString(name, " (exit code $1)")
			en = name + "\n" + Excerpt(strings.Join(toolLines(lines[:i], id), "\n")+"\n"+errOut)
			break
		}
	}
	return message.Rendered(ja, en)
}

// WHY: 見出しの名・選んだ理由・単位の表は日本語なので、残すと英語の落ちた理由に混じる
func toolLines(lines []string, id string) []string {
	head := -1
	for i, l := range lines {
		if strings.HasPrefix(l, "=== "+id+" ") && strings.HasSuffix(l, " ===") {
			head = i
		}
	}
	if head < 0 {
		return lines
	}
	kept, table := []string{"=== " + id + " ==="}, false
	for _, l := range lines[head+1:] {
		table = strings.HasPrefix(l, "| "+id+" の単位 ") || table && strings.HasPrefix(l, "|")
		own := strings.HasPrefix(l, id+" の単位を") || strings.HasPrefix(l, id+": ") && ownWords.MatchString(l)
		if !table && !own {
			kept = append(kept, l)
		}
	}
	return kept
}

//declscope:core

package command

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/platform/infrastructure/bounded"
)

const limit = 30 * time.Second

// WHY: 関数で直に呼ぶと、記録の版が違うときに配る側のプロセスごと別の実行ファイルに入れ替わる
type Own struct {
	Path string
	Log  io.Writer
	// WHY: 出力に書く知らせの言語。空なら日本語
	Language message.Language
}

func (o Own) Run(args ...string) int { return o.runWithin(limit, args...) }

func (o Own) runWithin(span time.Duration, args ...string) int {
	ctx, cancel := context.WithTimeout(context.Background(), span)
	defer cancel()
	cmd := bounded.Command(ctx, o.Path, args...)
	cmd.Stderr = o.Log
	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return 0
	case errors.As(err, &exit):
		return exit.ExitCode()
	}
	_, _ = fmt.Fprintln(o.Log, message.New("loopctl を起こせない: %s", "Cannot start loopctl: %s", err).In(o.Language)) // WHY: 書けないときは知らせる先が無く、終了コードで伝える
	return -1
}

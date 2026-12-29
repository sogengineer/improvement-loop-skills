//declscope:core

// WHY: ランナーは終了コードで道を分けないので、結果は終了コードでなく結果のファイルで伝える
package stepcli

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/orderfile"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/signal"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

const (
	exitOK    = 0
	exitError = 1
	exitUsage = 2

	orderFlag = "--order"
)

type builder func(o shape.Order) (wrap.Deps, error)

func Main(args []string, stdout, stderr io.Writer) int {
	return run(args, stdout, stderr, productionDeps, signal.Wait)
}

func run(args []string, stdout, stderr io.Writer, build builder, wait func() (func(), error)) int {
	if len(args) != 2 || args[0] != orderFlag {
		say(stderr, "使い方: loopctl step --order <入力のファイル>")
		return exitUsage
	}
	freeSlot, err := wait()
	if err != nil {
		say(stderr, "loopctl step: "+err.Error())
		return exitOK
	}
	order, err := orderfile.Read(args[1])
	if errors.Is(err, orderfile.ErrFormat) {
		say(stdout, "loopctl step: 入力の形の版がこの実行ファイルと違うので、何もせずに終わる")
		return exitOK
	}
	if err != nil {
		say(stderr, "loopctl step: "+err.Error())
		return exitError
	}
	deps, err := build(order)
	if err != nil {
		say(stderr, "loopctl step: "+err.Error())
		return exitError
	}
	deps.FreeSlot = freeSlot
	if err := wrap.Run(context.Background(), deps, order); err != nil {
		say(stderr, "loopctl step: "+message.FromError(err).In(deps.Language))
		return exitError
	}
	return exitOK
}

func say(w io.Writer, text string) {
	_, _ = fmt.Fprintln(w, text) // WHY: 書けないときは知らせる先が無く、終了コードで伝える
}

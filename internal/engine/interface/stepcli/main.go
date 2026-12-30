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
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/infrastructure/locale"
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
		say(stderr, message.New("使い方: loopctl step --order <入力のファイル>", "Usage: loopctl step --order <input file>").In(locale.Detect()))
		return exitUsage
	}
	freeSlot, err := wait()
	if err != nil {
		sayError(stderr, err, locale.Detect())
		return exitOK
	}
	order, err := orderfile.Read(args[1])
	if errors.Is(err, orderfile.ErrFormat) {
		say(stdout, "loopctl step: "+message.New("入力の形の版がこの実行ファイルと違うので、何もせずに終わる",
			"The input format version differs from this executable. Exiting without doing anything").In(locale.Detect()))
		return exitOK
	}
	if err != nil {
		sayError(stderr, err, locale.Detect())
		return exitError
	}
	deps, err := build(order)
	if err != nil {
		sayError(stderr, err, locale.Detect())
		return exitError
	}
	deps.FreeSlot = freeSlot
	if err := wrap.Run(context.Background(), deps, order); err != nil {
		sayError(stderr, err, deps.Language)
		return exitError
	}
	return exitOK
}

func sayError(w io.Writer, err error, l message.Language) {
	say(w, "loopctl step: "+message.FromError(err).In(l))
}

func say(w io.Writer, text string) {
	_, _ = fmt.Fprintln(w, text) // WHY: 書けないときは知らせる先が無く、終了コードで伝える
}

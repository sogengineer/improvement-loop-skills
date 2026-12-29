//declscope:core

package distributioncli

import (
	"errors"
	"flag"
	"io"
	"os"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardview"
	"github.com/sogengineer/improvement-loop-skills/internal/board/infrastructure/source"
	"github.com/sogengineer/improvement-loop-skills/internal/distribution/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/clock"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/settings"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

var errNoMoreRounds = message.Errorf("このループにはもう次の周が無い。loopctl init で次のループを作ってから置く",
	"This loop has no rounds left. Create the next loop with loopctl init, then file the request.")

func requestUsage() message.Text {
	return message.New(`使い方: loopctl request [--config <config.yaml>] "<困りごと>"`, `Usage: loopctl request [--config <config.yaml>] "<your problem>"`)
}

func Request(args []string, _ io.Reader, stdout, stderr io.Writer) int {
	term := machineTerminal(stdout, stderr)
	flags := flag.NewFlagSet("request", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	config := flags.String("config", "", "")
	if flags.Parse(args) != nil || flags.NArg() != 1 {
		term.Warn(requestUsage())
		return exitUsage
	}
	request, err := domain.NewRequest(flags.Arg(0))
	if errors.Is(err, domain.ErrEmptyRequest) {
		term.Warn(requestUsage())
		return exitUsage
	}
	if err != nil {
		return fail(term, err)
	}
	if *config == "" {
		if *config, err = rememberedConfig(); err != nil {
			term.Fail(err)
			return exitUsage
		}
	}
	s, err := settings.Read(*config)
	if err != nil {
		return fail(term, err)
	}
	term = loopTerminal(stdout, stderr, s)
	started, err := placeRequest(s, request)
	if err != nil {
		return fail(term, err)
	}
	term.Say(message.New("受け箱に置いた: %s", "Filed in the request inbox: %s", request.Title()))
	if !started {
		term.Say(message.New("loopctl runner で回し始める", "Start the loop with loopctl runner"))
	}
	return exitOK
}

func placeRequest(s settings.Settings, request domain.Request) (started bool, err error) {
	if _, err := os.Stat(settings.Record(s.Loop)); err == nil {
		snapshot, err := (&source.Source{Loop: s.Loop}).Read()
		if err != nil {
			return true, err
		}
		if !boardview.Build(snapshot, clock.Now()).NextRound {
			return true, errNoMoreRounds
		}
		// WHY: エンジンが読むのは始めたときの写し。今の設定の受け箱に置くと、拾われないことがある
		if s, err = settings.Read(settings.Pinned(s.Loop)); err != nil {
			return true, err
		}
		started = true
	}
	return started, source.PlaceRequest(s.Requests, request.Title(), request.Body())
}

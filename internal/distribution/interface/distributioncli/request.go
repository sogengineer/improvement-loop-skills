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
)

const requestUsage = `使い方: loopctl request [--config <config.yaml>] "<困りごと>"`

func Request(args []string, _ io.Reader, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("request", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	config := flags.String("config", "", "")
	if flags.Parse(args) != nil || flags.NArg() != 1 {
		say(stderr, requestUsage)
		return exitUsage
	}
	request, err := domain.NewRequest(flags.Arg(0))
	if errors.Is(err, domain.ErrEmptyRequest) {
		say(stderr, requestUsage)
		return exitUsage
	}
	if err != nil {
		return fail(stderr, err)
	}
	if *config == "" {
		if *config, err = rememberedConfig(); err != nil {
			say(stderr, err.Error())
			return exitUsage
		}
	}
	started, err := placeRequest(*config, request)
	if err != nil {
		return fail(stderr, err)
	}
	say(stdout, "受け箱に置いた: "+request.Title())
	if !started {
		say(stdout, "loopctl runner で回し始める")
	}
	return exitOK
}

func placeRequest(config string, request domain.Request) (started bool, err error) {
	s, err := settings.Read(config)
	if err != nil {
		return false, err
	}
	if _, err := os.Stat(settings.Pinned(s.Loop)); err == nil {
		snapshot, err := (&source.Source{Loop: s.Loop}).Read()
		if err != nil {
			return true, err
		}
		if !boardview.Build(snapshot, clock.Now()).NextRound {
			return true, errors.New("このループにはもう次の周が無い。loopctl init で次のループを作ってから置く")
		}
		// WHY: エンジンが読むのは始めたときの写し。今の設定の受け箱に置くと、拾われないことがある
		if s, err = settings.Read(settings.Pinned(s.Loop)); err != nil {
			return true, err
		}
		started = true
	}
	return started, source.PlaceRequest(s.Requests, request.Title(), request.Body())
}

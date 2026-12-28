//declscope:core

package distributioncli

import (
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/sogengineer/improvement-loop-skills/internal/distribution/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/engine"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/settings"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/interface/enginecli"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/recordfile"
	"github.com/sogengineer/improvement-loop-skills/internal/runner/interface/runnercli"
)

func rememberedConfig() (string, error) {
	here, err := newPlace()
	if err != nil {
		return "", err
	}
	config := here.repo().Remembered()
	if config == "" {
		return "", errors.New("どのループか分からない。対象のリポジトリで loopctl init を流すか、--config <config.yaml> を付ける")
	}
	if _, err := os.Stat(config); err != nil {
		return "", fmt.Errorf("設定 %s が無い。loopctl init で作り直す", config)
	}
	return config, nil
}

func Complete(args []string, stderr io.Writer) ([]string, int) {
	if !domain.TakesLoop(args) {
		return args, exitOK
	}
	config, written := domain.ConfigArgument(args)
	out := args
	if !written {
		var err error
		if config, err = rememberedConfig(); err != nil {
			say(stderr, err.Error())
			return args, exitUsage
		}
		out = domain.WithConfig(args, config)
	}
	if args[0] != "runner" {
		return out, exitOK
	}
	runs, foreground := runnercli.Runs(out[1:])
	if !runs {
		return out, exitOK
	}
	s, err := settings.Read(config)
	if err != nil {
		return out, exitOK // WHY: 読めない理由は、この後のランナーが伝える
	}
	record := settings.Record(s.Loop)
	_, unpinned := os.Stat(settings.Pinned(s.Loop))
	_, unrecorded := os.Stat(record)
	if errors.Is(unpinned, os.ErrNotExist) && errors.Is(unrecorded, os.ErrNotExist) {
		if code := enginecli.Start([]string{"--config", config}, io.Discard, stderr); code != exitOK {
			return out, code
		}
		if foreground {
			say(stderr, "ループを始めた。止めるときは Ctrl+C。進み具合は Loop Board か、別の端末の loopctl status で見る")
		}
		return out, exitOK
	}
	entries, err := recordfile.NewRecordReader(record).Entries()
	if foreground && err == nil && engine.Finished(entries) {
		say(stderr, "このループは終わっている。続けるなら loopctl init で次のループを作る")
	}
	return out, exitOK
}

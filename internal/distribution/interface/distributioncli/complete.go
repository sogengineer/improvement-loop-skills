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
	if !domain.WritesConfig(args) {
		config, err := rememberedConfig()
		if err != nil {
			say(stderr, err.Error())
			return args, exitUsage
		}
		args = domain.WithConfig(args, config)
	}
	if args[0] != "runner" {
		return args, exitOK
	}
	config, runs, foreground := runnercli.Runs(args[1:])
	if !runs {
		return args, exitOK
	}
	s, err := settings.Read(config)
	if err != nil {
		return args, exitOK // WHY: 読めない理由は、この後のランナーが伝える
	}
	entries, err := recordfile.NewRecordReader(settings.Record(s.Loop)).Entries()
	switch {
	case err != nil: // WHY: 別の形の版の記録でもここに来る。ランナーが、その版の実行ファイルに替わるか、理由を伝える
	case len(entries) == 0:
		if code := enginecli.Start([]string{"--config", config}, io.Discard, stderr); code != exitOK {
			return args, code
		}
		if foreground {
			say(stderr, "ループを始めた。止めるときは Ctrl+C。進み具合は Loop Board か、別の端末の loopctl status で見る")
		}
	case foreground && engine.Finished(entries):
		say(stderr, "このループは終わっている。続けるなら loopctl init で次のループを作る")
	}
	return args, exitOK
}

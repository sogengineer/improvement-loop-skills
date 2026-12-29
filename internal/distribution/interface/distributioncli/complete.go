//declscope:core

package distributioncli

import (
	"io"
	"os"

	"github.com/sogengineer/improvement-loop-skills/internal/distribution/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/engine"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/settings"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/interface/enginecli"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/interface/terminal"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/recordfile"
	"github.com/sogengineer/improvement-loop-skills/internal/runner/interface/runnercli"
)

var errNoLoop = message.Errorf("どのループか分からない。対象のリポジトリで loopctl init を流すか、--config <config.yaml> を付ける",
	"Cannot tell which loop you mean. Run loopctl init in the target repository, or add --config <config.yaml>.")

func rememberedConfig() (string, error) {
	here, err := newPlace()
	if err != nil {
		return "", err
	}
	config := here.repo().Remembered()
	if config == "" {
		return "", errNoLoop
	}
	if _, err := os.Stat(config); err != nil {
		return "", message.Errorf("設定 %s が無い。loopctl init で作り直す", "The settings %s do not exist. Create them again with loopctl init.", config)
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
			machineTerminal(io.Discard, stderr).Fail(err)
			return args, exitUsage
		}
		args = domain.WithConfig(args, config)
	}
	if args[0] != "runner" {
		return args, exitOK
	}
	return args, startLoop(args[1:], stderr)
}

func startLoop(args []string, stderr io.Writer) int {
	config, runs, foreground := runnercli.Runs(args)
	if !runs {
		return exitOK
	}
	s, err := settings.Read(config)
	if err != nil {
		return exitOK // WHY: 読めない理由は、この後のランナーが伝える
	}
	term := terminal.New(io.Discard, stderr, s.Language)
	entries, err := recordfile.NewRecordReader(settings.Record(s.Loop)).Entries()
	switch {
	case err != nil: // WHY: 別の形の版の記録でもここに来る。ランナーが、その版の実行ファイルに替わるか、理由を伝える
	case len(entries) == 0:
		if code := enginecli.Start([]string{"--config", config}, io.Discard, stderr); code != exitOK {
			return code
		}
		if foreground {
			term.Warn(message.New("ループを始めた。止めるときは Ctrl+C。進み具合は Loop Board か、別の端末の loopctl status で見る",
				"The loop has started. Press Ctrl+C to stop it. To follow it, open Loop Board or run loopctl status in another terminal."))
		}
	case foreground && engine.Finished(entries):
		term.Warn(message.New("このループは終わっている。続けるなら loopctl init で次のループを作る",
			"This loop has finished. To continue, create the next loop with loopctl init."))
	}
	return exitOK
}

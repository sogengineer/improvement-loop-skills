//declscope:core

package boardcli

import (
	"context"
	"io"
	"os"
	"strconv"

	"github.com/sogengineer/improvement-loop-skills/internal/board/infrastructure/makework"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/infrastructure/locale"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/interface/terminal"
)

// WHY: 画面の操作が切り離して起こすコマンドで、人が打つ物ではないので、使い方の説明は最小にする
func Video(args []string, _ io.Reader, stdout, stderr io.Writer) int {
	term := terminal.New(stdout, stderr, locale.Detect())
	run, ok := videoRun(args)
	if !ok {
		term.Warn(message.New("使い方: loopctl video work <番号>｜engine｜sample <声の番号> <速さ>",
			"Usage: loopctl video work <id> | engine | sample <voice> <speed>"))
		return exitUsage
	}
	self, err := os.Executable()
	if err != nil {
		term.Fail(message.Errorf("自分の実行ファイルの場所を引けない: %w", "Cannot locate this executable: %w", err))
		return exitError
	}
	studio, err := makework.NewStudio(self)
	if err == nil {
		err = run(context.Background(), studio)
	}
	if err != nil {
		term.Fail(err)
		return exitError
	}
	return exitOK
}

func videoRun(args []string) (func(context.Context, *makework.Studio) error, bool) {
	switch {
	case len(args) == 2 && args[0] == "work":
		return func(ctx context.Context, s *makework.Studio) error { return s.Work(ctx, args[1]) }, true
	case len(args) == 1 && args[0] == "engine":
		return func(ctx context.Context, s *makework.Studio) error { return s.Guard(ctx) }, true
	case len(args) == 3 && args[0] == "sample":
		speed, err := strconv.ParseFloat(args[2], 64)
		return func(ctx context.Context, s *makework.Studio) error { return s.MakeSample(ctx, args[1], speed) }, err == nil && speed > 0
	}
	return nil, false
}

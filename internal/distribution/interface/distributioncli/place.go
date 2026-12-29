//declscope:core

package distributioncli

import (
	"io"
	"os"
	"path/filepath"

	"github.com/sogengineer/improvement-loop-skills/internal/distribution/application"
	"github.com/sogengineer/improvement-loop-skills/internal/distribution/infrastructure/finish"
	"github.com/sogengineer/improvement-loop-skills/internal/distribution/infrastructure/loopfolder"
	"github.com/sogengineer/improvement-loop-skills/internal/distribution/infrastructure/repository"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/agentsettings"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/settings"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/infrastructure/locale"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/interface/terminal"
	"github.com/sogengineer/improvement-loop-skills/skills"
)

const (
	exitOK    = 0
	exitError = 1
	exitUsage = 2
)

type place struct{ dir, home, self string }

func newPlace() (place, error) {
	agentsettings.UnsetGitLocation()
	dir, err := os.Getwd()
	if err != nil {
		return place{}, message.Errorf("今のフォルダを引けない: %w", "Cannot find the current folder: %w", err)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return place{}, message.Errorf("ホームの場所を引けない: %w", "Cannot find your home folder: %w", err)
	}
	self, err := os.Executable()
	if err == nil {
		self, err = filepath.EvalSymlinks(self)
	}
	if err != nil {
		return place{}, message.Errorf("自分の実行ファイルの場所を引けない: %w", "Cannot find where this loopctl is installed: %w", err)
	}
	return place{dir: dir, home: home, self: self}, nil
}

func (p place) repo() application.Repository { return repository.NewRepository(p.dir) }

func (p place) folder() application.LoopFolder {
	return loopfolder.NewLoopFolder(p.home, skills.Rules(), loopfolder.RuleNames{Comments: skills.CommentPolicy, Screens: skills.UIPrinciples})
}

func (p place) finisher(in io.Reader, out, errOut io.Writer) application.Finisher {
	return finish.NewFinisher(p.self, in, out, errOut)
}

func machineTerminal(out, errOut io.Writer) terminal.Terminal {
	return terminal.New(out, errOut, locale.Detect())
}

// WHY: 始めたループは始めたときの写しで回る。今の設定で選ぶと、同じループの文が途中から別の言語になる
func loopTerminal(out, errOut io.Writer, s settings.Settings) terminal.Terminal {
	if pinned, err := settings.Read(settings.Pinned(s.Loop)); err == nil {
		s = pinned
	}
	return terminal.New(out, errOut, s.Language)
}

func fail(term terminal.Terminal, err error) int {
	term.Fail(err)
	return exitError
}

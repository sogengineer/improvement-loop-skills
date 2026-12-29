//declscope:core

package distributioncli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/sogengineer/improvement-loop-skills/internal/distribution/application"
	"github.com/sogengineer/improvement-loop-skills/internal/distribution/infrastructure/finish"
	"github.com/sogengineer/improvement-loop-skills/internal/distribution/infrastructure/loopfolder"
	"github.com/sogengineer/improvement-loop-skills/internal/distribution/infrastructure/repository"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/agentsettings"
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
		return place{}, fmt.Errorf("今のフォルダを引けない: %w", err)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return place{}, fmt.Errorf("ホームの場所を引けない: %w", err)
	}
	self, err := os.Executable()
	if err == nil {
		self, err = filepath.EvalSymlinks(self)
	}
	if err != nil {
		return place{}, fmt.Errorf("自分の実行ファイルの場所を引けない: %w", err)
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

func say(w io.Writer, text string) {
	_, _ = fmt.Fprintln(w, text) // WHY: 書けないときは知らせる先が無く、終了コードで伝える
}

func fail(w io.Writer, err error) int {
	say(w, err.Error())
	return exitError
}

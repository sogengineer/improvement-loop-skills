//declscope:core

package distributioncli

import (
	"errors"
	"io"
	"os/exec"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/infrastructure/locale"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/interface/terminal"
)

func Setup(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	machine := locale.Detect()
	term := terminal.New(stdout, stderr, machine)
	if len(args) > 0 {
		term.Warn(message.New("使い方: loopctl setup", "Usage: loopctl setup"))
		return exitUsage
	}
	here, err := newPlace()
	if err != nil {
		return fail(term, err)
	}
	err = here.finisher(stdin, stdout, stderr).Finish(machine)
	var exit *exec.ExitError
	switch {
	case err == nil:
		return exitOK
	case errors.As(err, &exit) && exit.ExitCode() > 0:
		return exit.ExitCode()
	}
	return fail(term, err)
}

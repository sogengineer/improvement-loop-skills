//declscope:core

package distributioncli

import (
	"errors"
	"io"
	"os/exec"
)

func Setup(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		say(stderr, "使い方: loopctl setup")
		return exitUsage
	}
	here, err := newPlace()
	if err != nil {
		return fail(stderr, err)
	}
	err = here.finisher(stdin, stdout, stderr).Finish()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return exitOK
	case errors.As(err, &exit) && exit.ExitCode() > 0:
		return exit.ExitCode()
	}
	return fail(stderr, err)
}

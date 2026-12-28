//declscope:core

package ledger

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
)

func sh(dir string, argv ...string) (int, string) {
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir = dir
	cmd.Env = cleanEnv(os.Environ())
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case errors.As(err, &exit):
		return exit.ExitCode(), out.String()
	case err != nil:
		return -1, err.Error()
	}
	return 0, out.String()
}

func noExec(string, []byte, ...string) (int, string) { return -1, "試験では外を起こさない" }

//declscope:core

// WHY: base の版の判定も回さないと、判定を弱めた差分がその弱い判定で通る
package ledger

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/platform/infrastructure/bounded"
)

const gateDir = "internal/devtools/ledger"

const (
	tailLines   = 12
	execTimeout = 900 * time.Second
)

type Exec func(dir string, stdin []byte, argv ...string) (code int, out string)

func RealExec(dir string, stdin []byte, argv ...string) (int, string) {
	ctx, cancel := context.WithTimeout(context.Background(), execTimeout)
	defer cancel()
	cmd := bounded.Command(ctx, argv[0], argv[1:]...)
	cmd.Dir = dir
	cmd.Env = cleanEnv(os.Environ())
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	out, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return 0, string(out)
	case ctx.Err() != nil:
		return -1, "時間切れ"
	case errors.As(err, &exit):
		return exit.ExitCode(), string(out)
	}
	return -1, err.Error()
}

func gateChanged(g Git, mb string) bool {
	if code, _ := g.Run("diff", "--quiet", mb, "--", gateDir); code != 0 {
		return true
	}
	_, others := g.Run("ls-files", "--others", "--exclude-standard", "--", gateDir)
	return strings.TrimSpace(others) != ""
}

func baseVersion(root string, g Git, mb, fail string, args []string, run Exec) []string {
	present, ok := g.existsIn(mb, gateDir)
	if !ok {
		return []string{fmt.Sprintf("%s base の %s の有無を取れない（git ls-tree が失敗）", strings.SplitN(fail, " ", 2)[0], gateDir)}
	}
	if !present || !gateChanged(g, mb) {
		return nil
	}
	tmp, err := os.MkdirTemp("", "ledger-base-")
	if err != nil {
		return []string{fmt.Sprintf("%s base の木を置く一時のフォルダを作れない（%s）", strings.SplitN(fail, " ", 2)[0], err)}
	}
	defer removeAll(tmp)
	code, archive := g.Run("archive", "--format=tar", mb)
	if untar, _ := run(tmp, []byte(archive), "tar", "-x", "-C", tmp); code != 0 || untar != 0 {
		return []string{fmt.Sprintf("%s base の木を取り出せない（git archive・tar が失敗）", strings.SplitN(fail, " ", 2)[0])}
	}
	argv := append([]string{"go", "run", "./cmd/loopctl", "dev", "ledger"}, args...)
	argv = append(argv, "--root", root, "--no-base-run")
	done, out := run(tmp, nil, argv...)
	if done == 0 {
		return nil
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	return []string{fmt.Sprintf(fail, strings.Join(lines[max(0, len(lines)-tailLines):], "\n"))}
}

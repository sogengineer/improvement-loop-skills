//declscope:core

// WHY: 親から GIT_DIR などを継ぐと対象が別のリポジトリへずれるので、GIT_* は引き継がない
package ledger

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

type Git struct{ Root string }

func (g Git) Run(args ...string) (int, string) {
	cmd := exec.Command("git", append([]string{"-c", "core.quotePath=false"}, args...)...)
	cmd.Dir = g.Root
	cmd.Env = cleanEnv(os.Environ())
	var out bytes.Buffer
	cmd.Stdout = &out
	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return 0, out.String()
	case errors.As(err, &exit):
		return exit.ExitCode(), out.String()
	}
	return -1, err.Error()
}

func cleanEnv(env []string) []string {
	out := make([]string, 0, len(env))
	for _, kv := range env {
		if !strings.HasPrefix(kv, "GIT_") {
			out = append(out, kv)
		}
	}
	return out
}

func (g Git) mergeBase(base string) (string, bool) {
	code, out := g.Run("merge-base", "HEAD", base)
	mb := strings.TrimSpace(out)
	return mb, code == 0 && mb != ""
}

func (g Git) existsIn(mb, rel string) (present, ok bool) {
	code, out := g.Run("ls-tree", "-z", "--name-only", mb, "--", rel)
	return strings.Trim(out, "\x00") != "", code == 0
}

func (g Git) showBase(mb, rel string) (content string, found bool, problems []string) {
	present, ok := g.existsIn(mb, rel)
	if !ok {
		return "", false, []string{fmt.Sprintf("G2 base の %s の有無を取れない（git ls-tree が失敗）", rel)}
	}
	if !present {
		return "", false, nil
	}
	code, out := g.Run("show", mb+":"+rel)
	if code != 0 {
		return "", false, []string{fmt.Sprintf("G2 base の %s を取り出せない（git show が失敗）", rel)}
	}
	return out, true, nil
}

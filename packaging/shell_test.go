//declscope:core

package packaging

import (
	"path/filepath"
	"regexp"
	"testing"
)

// WHY: Mac の sh は UTF-8 の端末で、$name のすぐ後ろの全角を名前の一部と読み、そこで落ちる
func TestScriptsBraceAVariableBeforeANonASCIILetter(t *testing.T) {
	t.Parallel()
	bare := regexp.MustCompile(`\$[A-Za-z_][A-Za-z0-9_]*[^\x00-\x7F]`)
	guards := filepath.Join("..", "plugins", "improvement-loop-guards", "bin")
	for _, path := range []string{"build", "loopctl-setup", "release", filepath.Join("npm", "loopctl"), filepath.Join(guards, "install"), filepath.Join(guards, "loopctl-hook")} {
		body := read(t, path)
		if body == "" {
			t.Errorf("%s を読めない", path)
		}
		if got := bare.FindAllString(body, -1); got != nil {
			t.Errorf("%s: 変数は ${名前} と書く: %q", path, got)
		}
	}
}

//declscope:core

package shellenv

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/platform/infrastructure/bounded"
)

const (
	// WHY: 画面が読みを諦めるより長く待つと、シェルが遅いだけで「記録を読めません」と出る
	limit    = 10 * time.Second
	fallback = "/bin/zsh"
	marker   = "\n__LOOP_BOARD_ENV__\n"
	// WHY: rc の別名が env を置き換えることがあるので、場所で呼ぶ
	script = `printf '\n__LOOP_BOARD_ENV__\n'; /usr/bin/env -0`
)

// WHY: シェル自身の位置や深さを重ねると、ここから起こすコマンドが別の場所にいると思い込む
var own = []string{"PWD", "OLDPWD", "SHLVL", "_"}

// WHY: PATH だけにすると、再開したランナーが端末から起こしたときと違う設定で動く
func Apply(ctx context.Context, shell string) error {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	if shell == "" {
		shell = fallback
	}
	out, err := bounded.Command(ctx, shell, "-lic", script).Output()
	if err != nil {
		return fmt.Errorf("ログインシェルの環境を取れない: %w", err)
	}
	vars := parse(string(out))
	if len(vars) == 0 {
		return errors.New("ログインシェルの環境を取れない: 出力に環境が無い")
	}
	for name, value := range vars {
		if err := os.Setenv(name, value); err != nil {
			return fmt.Errorf("環境 %s を重ねられない: %w", name, err)
		}
	}
	return nil
}

// WHY: rc やログアウトの出力が前後に混じるので、目じるしより後の、NUL で終わる物だけを読む
func parse(out string) map[string]string {
	_, after, found := strings.Cut(out, marker)
	if !found {
		return nil
	}
	entries := strings.Split(after, "\x00")
	vars := map[string]string{}
	for _, entry := range entries[:len(entries)-1] {
		name, value, ok := strings.Cut(entry, "=")
		if ok && name != "" && !slices.Contains(own, name) {
			vars[name] = value
		}
	}
	return vars
}

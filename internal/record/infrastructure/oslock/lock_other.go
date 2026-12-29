//go:build !unix

//declscope:namespace lock

// WHY: 配る実行ファイルは darwin と linux だけ（internal/platform）。ほかの OS でも lint で組み立てられるよう、ロックは取れないと返す
package oslock

import (
	"os"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

var ErrLockHeld = message.Errorf("この OS ではランナーのロックを取れない", "the runner lock cannot be taken on this OS")

func TryLock(string) (*os.File, error) {
	return nil, ErrLockHeld
}

func Hold(string) (*os.File, error) {
	return nil, ErrLockHeld
}

func Held(string) bool {
	return false
}

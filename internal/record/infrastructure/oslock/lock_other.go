//go:build !unix

//declscope:namespace lock

// WHY: 配る実行ファイルは darwin と linux だけ（internal/platform）。ほかの OS でも lint で組み立てられるよう、ロックは取れないと返す
package oslock

import (
	"errors"
	"os"
)

var ErrLockHeld = errors.New("この OS ではランナーのロックを取れない")

func TryLock(string) (*os.File, error) {
	return nil, ErrLockHeld
}

func Hold(string) (*os.File, error) {
	return nil, ErrLockHeld
}

func Held(string) bool {
	return false
}

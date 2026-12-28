//go:build unix

//declscope:core

package checkplan

import (
	"os"
	"syscall"
)

func withLock(path string, run func() error) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }() // WHY: ロックの置き場を閉じる誤りは、書いた結果に関わらない
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	defer func() { _ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN) }() // WHY: 閉じればロックも外れるので、外せなくても書いた結果は変えない
	return run()
}

//go:build unix

//declscope:namespace lock

package oslock

import (
	"errors"
	"os"
	"syscall"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

var ErrLockHeld = message.Errorf("ほかのプロセスがロックを持っている", "another process holds the lock")

// WHY: 後から来たランナーは待たずに終わる。ただし Held で見ているだけの相手は一瞬で離れるので、取り直す
func TryLock(path string) (*os.File, error) {
	for {
		f, err := hold(path, syscall.LOCK_EX|syscall.LOCK_NB)
		if !errors.Is(err, ErrLockHeld) || Held(path) {
			return f, err
		}
	}
}

func Hold(path string) (*os.File, error) {
	return hold(path, syscall.LOCK_EX)
}

func hold(path string, how int) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, message.Errorf("ロックのファイルを開けない: %w", "cannot open the lock file: %w", err)
	}
	if err := syscall.Flock(int(f.Fd()), how); err != nil {
		_ = f.Close() // WHY: ロックを取れなかったので、閉じる誤りより取れなかった理由を返す
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, ErrLockHeld
		}
		return nil, message.Errorf("ロックを取れない: %w", "cannot take the lock: %w", err)
	}
	return f, nil
}

// WHY: 生存は書き残した物でなく OS のロックで見る。持ち主が死ねば OS が外すので古い物が残らない
func Held(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() {
		_ = f.Close() // WHY: 読むだけで開いた。閉じればこちらの共有のロックも外れる
	}()
	return errors.Is(syscall.Flock(int(f.Fd()), syscall.LOCK_SH|syscall.LOCK_NB), syscall.EWOULDBLOCK)
}

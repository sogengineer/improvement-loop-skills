//go:build unix

//declscope:namespace exec

package binary

import (
	"syscall"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

// WHY: 入れ替わった先へロックを持ち越さないよう、ロックを取る前に呼ぶ
func Exec(path string, args, env []string) error {
	if err := syscall.Exec(path, append([]string{path}, args...), env); err != nil {
		return message.Errorf("版の実行ファイル %s に入れ替われない: %w", "Cannot switch to the versioned executable %s: %w", path, err)
	}
	return nil
}

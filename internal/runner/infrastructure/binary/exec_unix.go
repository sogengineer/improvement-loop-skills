//go:build unix

//declscope:namespace exec

package binary

import (
	"fmt"
	"syscall"
)

// WHY: 入れ替わった先へロックを持ち越さないよう、ロックを取る前に呼ぶ
func Exec(path string, args, env []string) error {
	if err := syscall.Exec(path, append([]string{path}, args...), env); err != nil {
		return fmt.Errorf("版の実行ファイル %s に入れ替われない: %w", path, err)
	}
	return nil
}

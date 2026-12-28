//go:build unix

//declscope:core

package launch

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"
)

// WHY: 同じセッションのまま起こすと、画面を配る側を Ctrl-C で止めたときランナーも止まる
func Detach(exe string, args []string, outPath string) error {
	out, err := os.OpenFile(outPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("ランナーの出力先を開けない: %w", err)
	}
	defer func() {
		_ = out.Close() // WHY: 子が同じファイルを持ち続けるので、親の側を閉じる誤りは響かない
	}()
	cmd := exec.Command(exe, args...)
	cmd.Stdout, cmd.Stderr = out, out
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("ランナーを起こせない: %w", err)
	}
	if err := cmd.Process.Release(); err != nil {
		return fmt.Errorf("起こしたランナーを手放せない: %w", err)
	}
	return nil
}

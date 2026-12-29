//go:build unix

//declscope:core

package launch

import (
	"os"
	"os/exec"
	"syscall"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

// WHY: 同じセッションのまま起こすと、画面を配る側を Ctrl-C で止めたときランナーも止まる
func Detach(exe string, args []string, outPath string) error {
	out, err := os.OpenFile(outPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return message.Errorf("ランナーの出力先を開けない: %w", "Cannot open the runner output file: %w", err)
	}
	defer func() {
		_ = out.Close() // WHY: 子が同じファイルを持ち続けるので、親の側を閉じる誤りは響かない
	}()
	cmd := exec.Command(exe, args...)
	cmd.Stdout, cmd.Stderr = out, out
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return message.Errorf("ランナーを起こせない: %w", "Cannot start the runner: %w", err)
	}
	if err := cmd.Process.Release(); err != nil {
		return message.Errorf("起こしたランナーを手放せない: %w", "Cannot release the started runner: %w", err)
	}
	return nil
}

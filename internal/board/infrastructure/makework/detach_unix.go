//go:build unix

//declscope:core

package makework

import (
	"os"
	"os/exec"
	"syscall"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

// WHY: ExtraFiles の1つ目は子の3番になる
const lockFD = 3

// WHY: launch.Detach はロックを子へ渡せない。別セッションでないと画面の停止で作業も止まる
func detach(exe string, args []string, dir, logPath string, lock *os.File) error {
	out, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return message.Errorf("動画作りの出力先を開けない: %w", "cannot open the video work output file: %w", err)
	}
	defer func() {
		_ = out.Close() // WHY: 子が同じファイルを持ち続けるので、親の側を閉じる誤りは響かない
	}()
	cmd := exec.Command(exe, args...)
	cmd.Dir, cmd.Stdout, cmd.Stderr = dir, out, out
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if lock != nil {
		cmd.ExtraFiles = []*os.File{lock}
	}
	if err := cmd.Start(); err != nil {
		return message.Errorf("動画作りのプロセスを起こせない: %w", "cannot start the video work process: %w", err)
	}
	if err := cmd.Process.Release(); err != nil {
		return message.Errorf("起こしたプロセスを手放せない: %w", "cannot release the started process: %w", err)
	}
	return nil
}

// WHY: 3番は Go の実行系も使うので、同じファイルと分かるまで触らない。孫へ継ぐとロックが空かない
func inheritedLock(path string) *os.File {
	var held syscall.Stat_t
	info, err := os.Stat(path)
	if err != nil || syscall.Fstat(lockFD, &held) != nil {
		return nil
	}
	want, ok := info.Sys().(*syscall.Stat_t)
	if !ok || want.Ino != held.Ino || want.Dev != held.Dev {
		return nil
	}
	syscall.CloseOnExec(lockFD)
	return os.NewFile(lockFD, path)
}

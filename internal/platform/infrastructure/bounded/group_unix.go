//go:build unix

//declscope:core

package bounded

import (
	"context"
	"errors"
	"os"
	"syscall"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

// WHY: 子を別の組に分けないと、時間切れで子だけが止まり、孫が親を失って残る
func GroupCommand(ctx context.Context, name string, args ...string) *Cmd {
	cmd := Command(ctx, name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		switch {
		case errors.Is(err, syscall.ESRCH):
			return os.ErrProcessDone
		case err != nil:
			return message.Errorf("子の組 %d を止められない: %w", "cannot stop child process group %d: %w", cmd.Process.Pid, err)
		}
		return nil
	}
	return cmd
}

//declscope:core

// WHY: runner の process は合図を待つ長い子を見張る物で、終わりを待って出力を読む短いコマンドには使えない
package bounded

import (
	"context"
	"errors"
	"os/exec"
	"time"
)

// WHY: 子が出力の管を孫に渡すと、Wait は孫の終わりまで待つ。時間切れか子の終わりの後は、この間だけ待って管を閉じる
const waitDelay = time.Second

// WHY: exec.Cmd の終了待ちを直に呼ぶと、exec.ErrWaitDelay で終了コード0の子を失敗に数える
type Cmd struct {
	*exec.Cmd
}

// WHY: 孫は呼んだ側の組に残す。エンジンの子はランナーがエンジンの組ごと止めるので、組を分けると止め損ねる
func Command(ctx context.Context, name string, args ...string) *Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.WaitDelay = waitDelay
	return &Cmd{Cmd: cmd}
}

func (c *Cmd) Run() error {
	return finished(c.Cmd.Run())
}

func (c *Cmd) Wait() error {
	return finished(c.Cmd.Wait())
}

func (c *Cmd) Output() ([]byte, error) {
	out, err := c.Cmd.Output()
	return out, finished(err)
}

func (c *Cmd) CombinedOutput() ([]byte, error) {
	out, err := c.Cmd.CombinedOutput()
	return out, finished(err)
}

// WHY: exec.ErrWaitDelay は子が自分で終了コード0で終わったときだけ返るので、誤りにしない
func finished(err error) error {
	if errors.Is(err, exec.ErrWaitDelay) {
		return nil
	}
	return err
}

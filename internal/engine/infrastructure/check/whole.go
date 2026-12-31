//declscope:core

package check

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/platform/infrastructure/bounded"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/oslock"
)

const (
	WholeName = "implement-check-command"

	wholeLimit = 10 * domain.Minute
	slotEvery  = domain.Minute / 60

	// WHY: ランナーの検査の空きと同じ名でないと、上限の数を超えて重いコマンドが走る
	slotName = "check-slot.%d.lock"

	// WHY: 126 はコマンドを実行できない、127 はコマンドが無い。違反とは読まない
	notExecutable, notFound = 126, 127
)

// WHY: 見張りは包みの管が閉じたら組ごと止め、止まるまで空きのロックを持つ。コマンドには管もロックも渡さない
const watched = `{ read -r _ <&3; kill -KILL 0; } >/dev/null 2>&1 &
exec 3<&- 4>&-
/bin/sh -c "$1"`

// WHY: 検査のコマンドは Until を持たないので、リースと空きの持ち方は別に受け取る
type Whole struct {
	Command, SlotDir string
	Slots            int
	Until            domain.Instant
	Wait             func(context.Context, domain.Span) error
}

func (c *checks) runWhole(ctx context.Context, cwd string) (bool, domain.Span, error) {
	w := c.cmds.Whole
	limit := wholeLimit
	if w.Until > 0 {
		limit = min(limit, domain.Span(w.Until-c.now()))
	}
	if limit <= 0 {
		return false, 0, message.Errorf("%s を回せない: リースの残りが無い", "Cannot run %s: the lease has no time left", WholeName)
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(limit)*time.Millisecond)
	defer cancel()
	slot, err := w.takeSlot(ctx)
	if err != nil {
		return false, 0, err
	}
	defer func() { _ = slot.Close() }() // WHY: 閉じられなくても、プロセスの終わりで OS が外す
	alive, held, err := os.Pipe()
	if err != nil {
		return false, 0, message.Errorf("%s を回せない: 見張りの管を作れない", "Cannot run %s: cannot create the pipe for the watcher", WholeName)
	}
	// WHY: 書く側を閉じると見張りが組ごと止めるので、コマンドの終わりを待ってから閉じる
	defer func() { _ = errors.Join(held.Close(), alive.Close()) }() // WHY: 閉じる誤りは結果を変えない
	cmd := bounded.GroupCommand(ctx, "/bin/sh", "-c", watched, "_", w.Command)
	cmd.Dir, cmd.Env, cmd.ExtraFiles = cwd, c.env, []*os.File{alive, slot}
	out, errOut := capture(cmd)
	passed, took, err := c.timed(cmd, message.New("%s を回せない", "Cannot run %s", WholeName), func(code int) error {
		if ctx.Err() != nil {
			return message.Errorf("%s が時間の上限（%d 分まで）で終わらない", "%s did not finish within the time limit (%d minutes at most)", WholeName, wholeLimit/domain.Minute)
		}
		if code < 0 || code == notExecutable || code == notFound {
			return message.Errorf("%s を起こせない（終了コード %d）", "Cannot start %s (exit code %d)", WholeName, code)
		}
		all := out.String() + "\n" + errOut.String()
		c.keep(WholeName, all)
		return message.Errorf("%s が落ちた（終了コード %w）: %s", "%s failed (exit code %w): %s", WholeName, wrap.CheckExitError(code), ruleExcerpt(all))
	})
	return passed, took, err
}

// WHY: 空きを待つ時間も上限に数える。数えないと、リースが切れて試行ごと失う
func (w Whole) takeSlot(ctx context.Context) (*os.File, error) {
	busy := message.Errorf("%s を回せない: 検査の空きが時間の上限まで空かない", "Cannot run %s: no check slot became free within the time limit", WholeName)
	broken := message.Errorf("%s を回せない: 検査の空きのロックを使えない", "Cannot run %s: cannot use the lock of the check slots", WholeName)
	if err := os.MkdirAll(w.SlotDir, 0o700); err != nil {
		return nil, broken
	}
	for {
		for i := 0; i < w.Slots; i++ {
			f, err := oslock.TryLock(filepath.Join(w.SlotDir, fmt.Sprintf(slotName, i)))
			switch {
			case err == nil:
				return f, nil
			case !errors.Is(err, oslock.ErrLockHeld):
				return nil, broken
			}
		}
		if w.Wait(ctx, slotEvery) != nil {
			return nil, busy
		}
	}
}

//go:build unix

//declscope:core

package agent

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
)

// WHY: エージェントが終了コード0で終わっても、裏に残したプロセスが出力の管を握ると、待つ上限の後に exec.ErrWaitDelay が返る。仕事は通っているので失敗に数えない（数えると試行を無駄にする）
func TestAnAgentThatExitsZeroSucceedsEvenIfABackgroundProcessHoldsTheOutput(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "background.pid")
	a := NewPlainAgent(fake(t, `cat >/dev/null
sleep 20 &
echo $! > "`+pidFile+`"
echo '{"type":"result","result":"こたえ","is_error":false,"usage":{"input_tokens":1,"output_tokens":1}}'`), os.Environ())
	t.Cleanup(func() {
		if raw, err := os.ReadFile(pidFile); err == nil {
			if pid, err := strconv.Atoi(strings.TrimSpace(string(raw))); err == nil {
				_ = syscall.Kill(pid, syscall.SIGKILL) // WHY: 試験の裏のプロセスを残さない。居なければ ESRCH
			}
		}
	})
	reply, _, err := a.Run(context.Background(), "", "", t.TempDir(), "依頼")
	if err != nil || reply != "こたえ" {
		t.Fatalf("終了コード0のエージェントは通るはず: %q %v", reply, err)
	}
}

//go:build unix

//declscope:core

package command

import (
	"bytes"
	"testing"
	"time"
)

func TestRunPassesTheExitCodeAndKeepsTheReasonInTheLog(t *testing.T) {
	var log bytes.Buffer
	own := Own{Path: "/bin/sh", Log: &log}
	if code := own.Run("-c", "exit 0"); code != 0 {
		t.Fatalf("通ったのに %d", code)
	}
	if code := own.Run("-c", "echo out; echo why >&2; exit 21"); code != 21 || log.String() != "why\n" {
		t.Fatalf("終了コード %d・ログ %q", code, log.String())
	}
	if code := own.runWithin(100*time.Millisecond, "-c", "exec sleep 5"); code == 0 || limit != 30*time.Second {
		t.Fatalf("終わらない子を上限で止めない: %d・%s", code, limit)
	}
	log.Reset()
	own.Path = "/nonexistent/loopctl"
	if code := own.Run(); code != -1 || log.Len() == 0 {
		t.Fatalf("起こせないとき: %d・%q", code, log.String())
	}
}

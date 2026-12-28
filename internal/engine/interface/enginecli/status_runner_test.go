//go:build unix

//declscope:core

package enginecli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/oslock"
)

func TestStatusSaysWhetherTheRunnerHoldsTheLoopLock(t *testing.T) {
	config, loop := writeConfig(t)
	if code, _, errOut := call(t, start, "--config", config); code != exitOK {
		t.Fatal(errOut)
	}
	running := func() bool {
		code, out, errOut := call(t, status, "--config", config, "--json")
		var view statusView
		if code != exitOK || json.Unmarshal([]byte(out), &view) != nil {
			t.Fatalf("状態 %d %s %s", code, out, errOut)
		}
		return view.Running
	}
	if running() {
		t.Fatal("ランナーを起こしていないのに、動いていると出した")
	}
	if err := os.MkdirAll(filepath.Dir(oslock.RunnerLock(loop)), 0o700); err != nil {
		t.Fatal(err)
	}
	lock, err := oslock.TryLock(oslock.RunnerLock(loop))
	if err != nil {
		t.Fatal(err)
	}
	if !running() {
		t.Fatal("ランナーがロックを持っているのに、動いていないと出した")
	}
	if _, err := oslock.TryLock(oslock.RunnerLock(loop)); err == nil {
		t.Fatal("状態を見た後に、ほかのランナーがロックを取れた（見る側がロックを持ち続けた）")
	}
	if err := lock.Close(); err != nil {
		t.Fatal(err)
	}
	if running() {
		t.Fatal("ランナーが終わってロックが外れたのに、動いていると出した")
	}
	if _, out, _ := call(t, status, "--config", config); !strings.Contains(out, "ランナーが動いていない") {
		t.Fatalf("文の状態に、ランナーが動いていないことが出ない: %s", out)
	}
}

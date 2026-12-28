//go:build unix

//declscope:namespace real

package scenario

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/oslock"
)

func TestScenarioRealCheckHoldsTheSlotWhileItRuns(t *testing.T) {
	t.Parallel()
	w := realRunnerWorld(t)
	check, started, finish := filepath.Join(w.root, "bin", "check"), filepath.Join(w.root, "check-started"), filepath.Join(w.root, "check-finish")
	if err := os.Remove(check); err != nil {
		t.Fatal(err)
	}
	body := "#!/bin/sh\n: > " + started + "\nn=0\nwhile [ ! -e " + finish + " ] && [ $n -lt 600 ]; do n=$((n + 1)); sleep 0.1; done\n"
	if err := os.WriteFile(check, []byte(body), 0o700); err != nil {
		t.Fatal(err)
	}
	runner := w.startRunner(false)
	there := func(path string) bool {
		_, err := os.Stat(path)
		return err == nil
	}
	w.until("検査が始まる", realLimit, func() bool { return there(started) })
	slot := filepath.Join(w.loop, "harness", "go-runner", "check-slot.0.lock")
	for i := 0; i < 10; i++ {
		time.Sleep(50 * time.Millisecond)
		if !oslock.Held(slot) {
			t.Fatal("検査が走っているのに空きが戻っている。上限が効かず、次の検査が重なる")
		}
	}
	if err := os.WriteFile(finish, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	w.until("公開まで進む（検査の空きが戻る）", realLimit, func() bool { return len(w.pullRequests()) == 1 })
	if code := w.haltRunner(runner); code != 0 {
		t.Fatalf("止めたランナーの終了コード %d", code)
	}
}

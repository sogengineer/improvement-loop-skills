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

func TestScenarioRealRulesCommandHoldsTheSlotOfTheRunner(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	started, finish := filepath.Join(root, "rules-started"), filepath.Join(root, "rules-finish")
	rules := ": > " + started + "; n=0; while [ ! -e " + finish + " ] && [ $n -lt 600 ]; do n=$((n + 1)); sleep 0.1; done"
	w := realRunnerWorld(t, "implement-check-command: '"+rules+"'")
	runner := w.startRunner(false)
	w.until("決まりのコマンドが始まる", realLimit, func() bool {
		_, err := os.Stat(started)
		return err == nil
	})
	slot := filepath.Join(w.loop, "harness", "go-runner", "check-slot.0.lock")
	for i := 0; i < 10; i++ {
		time.Sleep(50 * time.Millisecond)
		if !oslock.Held(slot) {
			t.Fatal("決まりのコマンドが走っているのに空きが戻っている。上限が効かず、検査と重なる")
		}
	}
	if err := os.WriteFile(finish, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	w.until("公開まで進む（空きが戻る）", realLimit, func() bool { return len(w.pullRequests()) == 1 })
	if code := w.haltRunner(runner); code != 0 {
		t.Fatalf("止めたランナーの終了コード %d\n%s", code, w.tail())
	}
}

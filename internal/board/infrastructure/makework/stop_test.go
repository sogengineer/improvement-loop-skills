//go:build unix

//declscope:core

package makework

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/board/domain/videomake"
)

// WHY: 親が先に終わる sh の下に孫を作る。組も親子も切れた形はこれで起きる
const orphaning = `sh -c 'sleep 60 & echo $! >> "$0"; wait' "$0" & echo $! >> "$0"; `

func livePids(t *testing.T, path string, want int) []int {
	t.Helper()
	var pids []int
	eventually(t, "プロセスの番号", func() bool {
		raw, _ := os.ReadFile(path) // WHY: まだ無ければ次の回で読む
		words := strings.Fields(string(raw))
		pids = make([]int, 0, len(words))
		for _, word := range words {
			pid, err := strconv.Atoi(word)
			if err != nil {
				t.Fatal(err)
			}
			pids = append(pids, pid)
		}
		return len(pids) == want
	})
	t.Cleanup(func() {
		for _, pid := range pids {
			_ = syscall.Kill(pid, syscall.SIGKILL) // WHY: 試験の子を残さない。居なければ ESRCH
		}
	})
	return pids
}

func gone(t *testing.T, pids []int) {
	t.Helper()
	for _, pid := range pids {
		eventually(t, "プロセス "+strconv.Itoa(pid)+" が止まる", func() bool { return syscall.Kill(pid, 0) != nil })
	}
}

func TestHaltStopsOrphanedGrandchildrenInTheFolderAndLeavesOthers(t *testing.T) {
	dir, outside, notes := t.TempDir(), t.TempDir(), t.TempDir()
	inside, kept := filepath.Join(notes, "inside"), filepath.Join(notes, "outside")
	for folder, pidFile := range map[string]string{dir: inside, outside: kept} {
		if err := detach("/bin/sh", []string{"-c", orphaning, pidFile}, folder, filepath.Join(notes, "log"), nil); err != nil {
			t.Fatal(err)
		}
	}
	stopped, others := livePids(t, inside, 2), livePids(t, kept, 2)
	if err := halt(dir); err != nil {
		t.Fatal(err)
	}
	gone(t, stopped)
	for _, pid := range others {
		if syscall.Kill(pid, 0) != nil {
			t.Fatal("フォルダの外で働くプロセスを止めた")
		}
	}
}

func TestDropStopsEveryProcessAndRemovesTheFolder(t *testing.T) {
	_, _ = newTestStore(t) // WHY: 状態の場所を試験のフォルダにする
	studio, err := NewStudio("unused")
	if err != nil {
		t.Fatal(err)
	}
	notes := filepath.Join(t.TempDir(), "pids")
	studio.spawn = func(_ []string, dir, log string, lock *os.File) error {
		return detach("/bin/sh", []string{"-c", orphaning + "wait", notes}, dir, log, lock)
	}
	if refused, err := studio.Flow.Ask(videomake.NewTarget("loop", "o/r", 1), testOrder(t, openOrder)); err != nil || refused != videomake.Accepted {
		t.Fatal(refused, err)
	}
	pids := livePids(t, notes, 2)
	state, status, err := studio.Flow.Look()
	if err != nil || status != videomake.StatusWorking {
		t.Fatal(status, err)
	}
	if refused, err := studio.Flow.Drop(state.Current()); err != nil || refused != videomake.Accepted {
		t.Fatal(refused, err)
	}
	gone(t, pids)
	if exists(studio.Flow.Store.Dir(state.Current())) {
		t.Fatal("フォルダが残った")
	}
}

//go:build unix

//declscope:namespace occupancy

package occupancy

import (
	"os/exec"
	"testing"
)

func TestOccupancyParseMarksUnfinishedRows(t *testing.T) {
	rows, unfinished := occupancyParse("p10\ncbash\nn/wt/a\np11\ncsleep\np12\nczsh\nn/home\n")
	if len(rows) != 2 || rows[0].pid != 10 || rows[0].cwd != "/wt/a" || len(unfinished) != 1 || unfinished[0] != 11 {
		t.Fatalf("読み違えた: %+v %v", rows, unfinished)
	}
}

func TestOccupancySeesAProcessInTheWorktree(t *testing.T) {
	if _, err := exec.LookPath("lsof"); err != nil {
		t.Skip("lsof が無い")
	}
	dir := t.TempDir()
	cmd := exec.Command("sleep", "30")
	cmd.Dir = dir
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	port := NewOccupancy()
	found, err := port.Occupants([]string{dir})
	_ = cmd.Process.Kill() // WHY: 起こした子を止める。止めた後の確かめは Wait が受ける
	_ = cmd.Wait()         // WHY: 止めた子の終わりの理由は確かめに要らない
	if err != nil || len(found) != 1 {
		t.Fatalf("worktree に居る子が見えるはず: %v %v", found, err)
	}
	after, err := port.Occupants([]string{dir})
	if err != nil || len(after) != 0 {
		t.Fatalf("居なくなった後は見えないはず: %v %v", after, err)
	}
}

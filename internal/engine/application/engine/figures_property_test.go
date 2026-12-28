//declscope:core

package engine

import (
	"fmt"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func tableCell(table, id string) string {
	for _, line := range strings.Split(table, "\n") {
		if strings.HasPrefix(line, "| "+id+" |") {
			cells := strings.Split(line, "|")
			return strings.TrimSpace(cells[len(cells)-2])
		}
	}
	return ""
}

func TestFiguresWriteDashNotZeroWhenThereIsNothingToDivideByAndCountTheGaps(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		gaps := rapid.IntRange(0, 6).Draw(rt, "gaps")
		entries := []domain.Entry{domain.NewLoopStartedEntry(0, "go-2", "d", 1)}
		for i := 0; i < gaps; i++ {
			run := domain.NewRun(domain.StepIntake, domain.NewTarget("", ""), 1)
			end, err := domain.NewJudgedEntry(domain.NewStamp(domain.Instant(10+i), 1, "r1", int64(i+1)), run, domain.GateRedo, false, "{}")
			if err != nil {
				rt.Fatal(err)
			}
			entries = append(entries, end.WithSeat("m", ""))
		}
		table := FiguresTable(entries, 1, nil)
		for _, id := range []string{"N1", "N5", "N10"} {
			if cell := tableCell(table, id); cell != figuresNone {
				rt.Fatalf("%s の割合は分母が0なので %q と書く: %q", id, figuresNone, cell)
			}
		}
		if cell := tableCell(table, "N8"); !strings.HasPrefix(cell, fmt.Sprintf("トークンの欠け %d 行", gaps)) {
			rt.Fatalf("N8 の欠けの数 %q（期待 %d）", cell, gaps)
		}
	})
}

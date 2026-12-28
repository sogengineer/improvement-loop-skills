//go:build unix

//declscope:namespace real

package scenario

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/scenario/script"
)

func TestScenarioRealShortOfSpaceHoldsOnlyTheThemeUntilThereIsRoom(t *testing.T) {
	t.Parallel()
	w := realRunnerWorld(t)
	const lane = "r1/quick-load"
	w.script.Second = "quick-load"
	w.saveScript()
	short := filepath.Join(w.root, "short-of-space")
	if err := os.WriteFile(short, []byte("quick-load"), 0o600); err != nil {
		t.Fatal(err)
	}
	asked := func() int {
		return w.count(domain.RunEnded, func(e domain.Entry) bool { return e.Lane() == lane && e.Outcome() == domain.Asked })
	}
	retry := func() {
		w.sys.answer(w, lane, result.Answer{Question: "free-space", Choice: "retry"})
	}
	runner := w.startRunner(false)
	w.until("空きの足りないテーマが答え待ちになる", realLimit, func() bool { return w.laneState(lane) == "awaiting_answer" })
	w.until("別のテーマは PR まで進む", realLimit, func() bool { return len(w.pullRequests()) == 1 })
	shown := strings.Join(w.sys.screen(w).questions, "\n")
	if !strings.Contains(shown, "空きは 1.5GB で、下限の 20GB ") || !strings.Contains(shown, "もう一度") || strings.Contains(shown, "/") {
		t.Fatalf("画面の問いに、空き・下限・もう一度が無いか、パスがある: %s", shown)
	}
	retry()
	w.until("足りないままなら、また答え待ちになる", realLimit, func() bool { return asked() == 2 && w.laneState(lane) == "awaiting_answer" })
	rec, _ := domain.FoldRecord(w.entries())
	if l, use := rec.Lane(lane), rec.ThemeUse(lane); l.TriesAt(domain.StepDesign) != 0 || l.Total() != 0 || use.Tries() != 0 {
		t.Fatalf("空きの不足を試行に数えた: ステップ %d・レーン %d・テーマ %d", l.TriesAt(domain.StepDesign), l.Total(), use.Tries())
	}
	started := func() bool {
		return slices.ContainsFunc(w.starts(), func(s script.Start) bool { return s.Lane == lane })
	}
	if started() {
		t.Fatal("空きが足りないのに、エージェントを起こした")
	}
	if err := os.Remove(short); err != nil {
		t.Fatal(err)
	}
	retry()
	w.until("空けた後の「もう一度」で設計が通る", realLimit, func() bool { return w.passed(lane, domain.StepDesign) != nil })
	first := w.count(domain.Issued, func(e domain.Entry) bool {
		return e.Lane() == lane && e.Run().Step() == domain.StepDesign && e.Run().Attempt() == 1
	})
	if first != 3 || asked() != 2 || !started() {
		t.Fatalf("1回目の試行としての設計の始まりが %d 回（3回のはず）・問い %d 回（2回のはず）・エージェントを起こした %v", first, asked(), started())
	}
	if code := w.haltRunner(runner); code != 0 {
		t.Fatalf("止めたランナーの終了コード %d", code)
	}
}

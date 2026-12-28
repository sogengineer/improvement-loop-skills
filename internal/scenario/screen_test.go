//go:build unix

//declscope:namespace screen

package scenario

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/scenario/script"
)

var screenSix = map[string]bool{"pending": true, "running": true, "up_for_reschedule": true, "escalated": true, "awaiting_answer": true, "closed": true}

var screenSymbol = regexp.MustCompile("[`]|[A-Za-z0-9_-]+/[A-Za-z0-9_./-]+|\\.(go|ts|py|json|md)\\b|\\b[0-9a-f]{7,40}\\b")

func TestScenarioScreenSaysWhoseTurnWhileStuck(t *testing.T) {
	t.Parallel()
	w := realWorld(t)
	w.require(capBoard)
	w.leaseMS = 2000
	w.rule(string(domain.StepDesign), script.DoHang, 1)
	runner := w.startRunner(false)
	w.until("design のエージェントが固まる", flowLimit, func() bool {
		return len(w.briefs(domain.StepDesign)) == 1 && len(w.liveAgents()) > 0
	})
	stuck := w.sys.screen(w).themes[flowThemeLane]
	if stuck.state != "running" || stuck.turns != 0 || stuck.title == "" {
		t.Fatalf("固まった間の画面のテーマが、実行中・対応待ちなし・題を言っていない: %+v", stuck)
	}
	w.until("リースが切れて起こし直す", flowLimit, func() bool { return len(w.briefs(domain.StepDesign)) >= 2 })
	w.until("周が終わる", flowLimit, flowFinished(w))
	screenConsistent(t, w)
	if code := w.haltRunner(runner); code != 0 {
		t.Fatalf("止めたランナーの終了コード %d", code)
	}
}

func TestScenarioStateIsOneOfSixAfterCrashAndAtTheEnd(t *testing.T) {
	t.Parallel()
	w := realWorld(t)
	w.require(capBoard)
	w.rule(string(domain.StepDesign), script.DoCrash, 1)
	runner := w.startRunner(false)
	w.until("design が落ちて記録される", flowLimit, func() bool {
		return w.count(domain.RunEnded, func(e domain.Entry) bool { return e.Reason() == domain.NoReply }) > 0
	})
	screenConsistent(t, w)
	w.until("周が終わる", flowLimit, flowFinished(w))
	screenConsistent(t, w)
	if code := w.haltRunner(runner); code != 0 {
		t.Fatalf("止めたランナーの終了コード %d", code)
	}
}

func screenConsistent(t *testing.T, w *world) {
	t.Helper()
	before := w.sys.lanes(w)
	view := w.sys.screen(w)
	after := w.sys.lanes(w)
	for lane, state := range after {
		if !screenSix[state] {
			t.Fatalf("レーン %s の状態 %q は6つのどれでもない", lane, state)
		}
		if domain.ThemeOf(lane) != lane {
			continue
		}
		shown, allowed := view.themes[lane], append(screenAllowed(before, lane), screenAllowed(after, lane)...)
		if !slices.Contains(allowed, shown.state) || shown.title == "" {
			t.Fatalf("テーマ %s の画面のデータ %+v が、記録のレーンの状態 %q と食い違う", lane, shown, state)
		}
	}
	for _, text := range append(append([]string(nil), view.texts...), view.questions...) {
		if screenSymbol.MatchString(text) {
			t.Fatalf("画面のデータの文に内部の記号・パス・ハッシュがある: %q", text)
		}
	}
}

// WHY: 画面はレーンでなくテーマを出す。スライスのレーンが止まっても、テーマが止まって見えなければならない
func screenAllowed(lanes map[string]string, theme string) []string {
	has := func(state string) bool {
		for lane, s := range lanes {
			if s == state && domain.ThemeOf(lane) == theme {
				return true
			}
		}
		return false
	}
	switch {
	case has("escalated"):
		return []string{"escalated"}
	case has("awaiting_answer"):
		return []string{"asking"}
	case lanes[theme] == "closed":
		return []string{"awaiting_merge", "merged", "abandoned"}
	case has("running"):
		return []string{"running"}
	}
	return []string{"waiting", "received", "rescheduled", "paused"}
}

func TestScenarioAbandonedThemeIsListedWithAReason(t *testing.T) {
	t.Parallel()
	w := realWorld(t)
	w.require(capBoard)
	w.rule(string(domain.StepIntake), script.DoPremise)
	w.rule(string(domain.StepDesign), script.DoPremise)
	runner := w.startRunner(false)
	w.until("周が終わる", flowLimit, flowFinished(w))
	if n := w.count(domain.RunEnded, func(e domain.Entry) bool { return e.Decision() == domain.GateAbandon }); n != 1 {
		t.Fatalf("打ち切りの実行の終わりが %d 行（1行のはず）", n)
	}
	if len(w.pullRequests()) != 0 {
		t.Fatal("打ち切ったテーマが PR を出した")
	}
	view := w.sys.screen(w)
	if len(view.abandoned) != 1 || view.abandoned[0] == "" || screenSymbol.MatchString(view.abandoned[0]) {
		t.Fatalf("打ち切りの理由が人の言葉で一覧に出ていない: %v", view.abandoned)
	}
	if code := w.haltRunner(runner); code != 0 {
		t.Fatalf("止めたランナーの終了コード %d", code)
	}
}

func TestScenarioSymbolQuestionIsSentBack(t *testing.T) {
	t.Parallel()
	w := realWorld(t)
	w.require(capBoard)
	w.rule(string(domain.StepDesign), script.DoSymbolAsk, 1)
	runner := w.startRunner(false)
	w.until("周が終わる", flowLimit, flowFinished(w))
	refused := w.count(domain.RunEnded, func(e domain.Entry) bool { return e.Reason() == domain.ReplyRefused })
	if refused != 1 {
		t.Fatalf("記号入りの問いの差し戻しが %d 行（1行のはず）", refused)
	}
	w.noQuestion()
	if briefs := w.briefs(domain.StepDesign); len(briefs) != 2 || !strings.Contains(briefs[1], "問い") {
		t.Fatalf("差し戻しの文が次の design の依頼文に入っていない（%d 回）", len(briefs))
	}
	for _, q := range w.sys.screen(w).questions {
		if screenSymbol.MatchString(q) {
			t.Fatalf("記号入りの問いが画面のデータに出た: %q", q)
		}
	}
	if code := w.haltRunner(runner); code != 0 {
		t.Fatalf("止めたランナーの終了コード %d", code)
	}
}

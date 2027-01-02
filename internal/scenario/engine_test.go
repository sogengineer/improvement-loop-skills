//go:build unix

//declscope:namespace engine

package scenario

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/scenario/script"
)

func TestScenarioFlakyTestIsQuarantined(t *testing.T) {
	t.Parallel()
	w := worldNew(t)
	w.require(capQuarantine)
	w.rule(string(domain.StepCheck), script.DoFlaky, 1)
	runner := w.startRunner(false)
	w.until("周が終わる", flowLimit, flowFinished(w))
	w.onePullRequest()
	w.noQuestion()
	check := w.passed(flowThemeLane, domain.StepCheck)
	if check == nil || len(check.Check.Quarantined) != 1 {
		t.Fatalf("通った検査が、落ちたテストを隔離していない: %+v", check)
	}
	failed := w.count(domain.CheckRan, func(e domain.Entry) bool { return !e.Passed() })
	if failed == 0 {
		t.Fatal("落ちた検査の組が記録に無い（隔離の元が残っていない）")
	}
	retro := w.passed(flowRoundLane, domain.StepRetro)
	if retro == nil || !engineRequested(retro, "不安定") {
		t.Fatal("隔離したテストが、次の周への要求として残っていない")
	}
	if code := w.haltRunner(runner); code != 0 {
		t.Fatalf("止めたランナーの終了コード %d", code)
	}
}

func engineRequested(r *result.Step, word string) bool {
	for _, req := range r.Retro.Requests {
		if strings.Contains(req.Title+req.Text, word) {
			return true
		}
	}
	return false
}

func TestScenarioOldFormatLoopIsLeftAlone(t *testing.T) {
	t.Parallel()
	w := worldNew(t)
	w.require(capOldFormat)
	old := []byte(`{"format":1,"kind":"booted","at":"2026-01-01T00:00:00Z"}` + "\n")
	path := w.sys.recordPath(w)
	if err := os.WriteFile(path, old, 0o600); err != nil {
		t.Fatal(err)
	}
	runner := w.startRunner(false)
	w.until("古い形と言う", flowLimit, func() bool { return strings.Contains(w.tail(), "古い形") })
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, old) {
		t.Fatalf("古い形の記録を書き換えた: %q", got)
	}
	if n := len(w.starts()); n != 0 {
		t.Fatalf("古い形のループでエージェントを %d 回起こした", n)
	}
	matches, _ := filepath.Glob(filepath.Join(w.loop, "*.jsonl")) // WHY: 読めなければ0件で、下で落ちる
	if len(matches) != 1 {
		t.Fatalf("古い形のループに新しい記録のファイルを作った: %v", matches)
	}
	w.crashRunner(runner)
}

func TestScenarioReviewSeatAtUsageLimitIsReplaced(t *testing.T) {
	t.Parallel()
	w := worldNew(t)
	w.require(capSeat)
	w.script.ResetAt = 4102444800
	w.script.Rules = append(w.script.Rules, script.Rule{Step: string(domain.StepReview), Agent: "codex", Do: script.DoUsageLimit})
	w.saveScript()
	runner := w.startRunner(false)
	w.until("周が終わる", flowLimit, flowFinished(w))
	w.onePullRequest()
	deferred := w.count(domain.RunEnded, func(e domain.Entry) bool {
		return e.Run().Step() == domain.StepReview && e.Outcome() == domain.Deferred && e.Reason() == domain.UsageLimit
	})
	seats := map[string]bool{}
	for _, e := range w.entries() {
		if e.Kind() == domain.Issued && e.Run().Step() == domain.StepReview {
			seats[e.Seat()] = true
		}
	}
	if deferred == 0 || len(seats) < 2 {
		t.Fatalf("上限に当たった独立レビューが、再スケジュールの後に代わりの席へ移っていない（再スケジュール %d・席 %v）", deferred, seats)
	}
	if body := w.pullRequests()[0].Body; !strings.Contains(body, "代わりの席") {
		t.Fatalf("PR の本文に、代わりの席で独立レビューをした断り書きが無い: %q", body)
	}
	if code := w.haltRunner(runner); code != 0 {
		t.Fatalf("止めたランナーの終了コード %d", code)
	}
}

func TestScenarioRealReviewSeatThatAlwaysFailsIsReplacedWithoutAHuman(t *testing.T) {
	t.Parallel()
	// WHY: 替え玉の系は席の替えを持たず skip するので、本物の loopctl で回す
	w := realWorld(t)
	path := filepath.Join(w.root, "config.yaml")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	config := strings.Replace(string(raw), "second-opinion-fallback: none", "second-opinion-fallback: fable", 1)
	if err := os.WriteFile(path, []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	// WHY: ループは始めたときの設定の写しを読むので、書き換えた設定で始め直さないと代わりの席が空のまま
	if err := os.RemoveAll(w.loop); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(w.loop, 0o700); err != nil {
		t.Fatal(err)
	}
	start := exec.Command(w.sys.runner(w, false).Path, "start", "--config", path)
	start.Env, start.Dir = w.env, w.root
	if out, err := start.CombinedOutput(); err != nil {
		t.Fatalf("始め直せない: %v\n%s", err, out)
	}
	w.script.Rules = append(w.script.Rules, script.Rule{Step: string(domain.StepReview), Agent: "codex", Do: script.DoCrash})
	w.saveScript()
	runner := w.startRunner(false)
	w.until("周が終わる", flowLimit*2, flowFinished(w))
	w.onePullRequest()
	w.noQuestion()
	body := w.pullRequests()[0].Body
	if !strings.Contains(body, "代わりの席（fable）") || !strings.Contains(body, "読める返答が無かった") {
		t.Fatalf("PR の本文に、代わりの席と訳が無い: %q", body)
	}
	if code := w.haltRunner(runner); code != 0 {
		t.Fatalf("止めたランナーの終了コード %d", code)
	}
}

//go:build unix

//declscope:namespace flow

package scenario

import (
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/scenario/script"
)

//declscope:shared
const (
	flowLimit     = 60 * time.Second
	flowRoundLane = "r1"
	flowThemeLane = "r1/" + worldTheme
)

//declscope:shared
func flowFinished(w *world) func() bool {
	return func() bool { return w.laneState(flowRoundLane) == "closed" }
}

func TestScenarioEightStepsEndToEnd(t *testing.T) {
	t.Parallel()
	w := worldNew(t)
	w.rule(string(domain.StepReview), script.DoFinding, 1)
	runner := w.startRunner(false)
	w.until("PR が出る", flowLimit, func() bool { return len(w.pullRequests()) == 1 })
	w.git(w.project, "commit", "--allow-empty", "-q", "-m", "ほかの PR のマージ")
	w.git(w.project, "push", "-q", "origin", "HEAD:main")
	mergeLane := flowThemeLane + "/" + standinMainLane
	w.until("マージ後の取り込みと振り返りが済む", flowLimit, func() bool { return w.laneState(mergeLane) == "closed" && flowFinished(w)() })
	w.onePullRequest()
	for _, id := range domain.StepIDs() {
		if w.count(domain.RunEnded, func(e domain.Entry) bool { return e.Run().Step() == id && e.Decision() == domain.GatePass }) == 0 {
			t.Fatalf("ステップ %s が一度も通っていない", id)
		}
	}
	for _, slice := range []string{"s1", "s2"} {
		if w.laneState(flowThemeLane+"/"+slice) != "closed" {
			t.Fatalf("スライス %s のレーンが閉じていない: %v", slice, w.sys.lanes(w))
		}
	}
	if n := w.count(domain.RunEnded, func(e domain.Entry) bool { return e.Decision() == domain.GateBack }); n != 1 {
		t.Fatalf("レビューの戻りが %d 回（1往復のはず）", n)
	}
	if fix := w.passed(flowThemeLane, domain.StepImplement); fix == nil || len(fix.Implement.Commits) == 0 {
		t.Fatal("レビューの直しの実装が、テーマのレーンでコミットを残していない")
	}
	if heads := w.git(w.origin, "rev-parse", worldBranch); !strings.Contains(w.git(w.origin, "log", "--format=%s", heads), "ほかの PR のマージ") {
		t.Fatal("マージ後の取り込みが、PR のブランチへ main を入れていない")
	}
	known := map[domain.EntryKind]bool{}
	for _, k := range domain.EntryKinds() {
		known[k] = true
	}
	for _, e := range w.entries() {
		if !known[e.Kind()] {
			t.Fatalf("10の内にない行の種類 %q", e.Kind())
		}
	}
	flowOneRecord(t, w)
	if code := w.haltRunner(runner); code != 0 {
		t.Fatalf("止めたランナーの終了コード %d\n%s", code, w.tail())
	}
}

func TestScenarioRecordIsOneSystem(t *testing.T) {
	t.Parallel()
	w := worldNew(t)
	runner := w.startRunner(false)
	w.until("周が終わる", flowLimit, flowFinished(w))
	flowOneRecord(t, w)
	if code := w.haltRunner(runner); code != 0 {
		t.Fatalf("止めたランナーの終了コード %d", code)
	}
}

func flowOneRecord(t *testing.T, w *world) {
	t.Helper()
	var records []string
	err := filepath.WalkDir(w.loop, func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(path, ".jsonl") {
			records = append(records, filepath.Base(path))
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 || records[0] != filepath.Base(w.sys.recordPath(w)) {
		t.Fatalf("ループのフォルダの記録のファイルが1つでない: %v", records)
	}
}

func TestScenarioRefusedRepliesEscalateAtTheRunnerLimit(t *testing.T) {
	t.Parallel()
	w := worldNew(t)
	w.rule(string(domain.StepDesign), script.DoRefuse)
	runner := w.startRunner(false)
	w.until("テーマのレーンがエスカレーション済みになる", flowLimit, func() bool { return w.laneState(flowThemeLane) == "escalated" })
	if cause := w.escalation(flowThemeLane); cause != domain.LimitReached {
		t.Fatalf("エスカレーションの訳が %q（limit_reached のはず）", cause)
	}
	briefs := w.briefs(domain.StepDesign)
	if len(briefs) != 3 {
		t.Fatalf("design を %d 回起こした（ステップの表の試行3回のはず）", len(briefs))
	}
	if !strings.Contains(briefs[1], "loop-result の囲みが無い") {
		t.Fatal("合わない所の文が、次の試行の依頼文に入っていない")
	}
	if n := w.count(domain.EscalatedKind, func(e domain.Entry) bool { return e.Lane() == flowThemeLane }); n != 1 {
		t.Fatalf("エスカレーションの行が %d 枚（1枚のはず）", n)
	}
	if code := w.haltRunner(runner); code != 0 {
		t.Fatalf("止めたランナーの終了コード %d", code)
	}
}

func TestScenarioAnswerStaysInEveryBrief(t *testing.T) {
	t.Parallel()
	w := worldNew(t)
	w.rule(string(domain.StepDesign), script.DoAsk, 1)
	w.rule(string(domain.StepDesign), script.DoCrash, 2, 3)
	runner := w.startRunner(false)
	w.until("テーマのレーンが答え待ちになる", flowLimit, func() bool { return w.laneState(flowThemeLane) == "awaiting_answer" })
	w.sys.answer(w, flowThemeLane, result.Answer{Question: "question-1", Choice: "keep", Text: flowAnswerText})
	w.until("周が終わる", flowLimit, flowFinished(w))
	briefs := w.briefs(domain.StepDesign)
	if len(briefs) != 4 {
		t.Fatalf("design を %d 回起こした（問い1・落ちる2・通る1のはず）", len(briefs))
	}
	for i, b := range briefs[1:] {
		if !strings.Contains(b, flowAnswerText) {
			t.Fatalf("答えた後 %d 回目の design の依頼文に答えが無い", i+1)
		}
	}
	w.onePullRequest()
	if code := w.haltRunner(runner); code != 0 {
		t.Fatalf("止めたランナーの終了コード %d", code)
	}
}

//declscope:shared
const flowAnswerText = "受け入れの条件は今の案のまま進めてください"

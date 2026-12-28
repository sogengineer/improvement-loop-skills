//go:build unix

//declscope:namespace crash

package scenario

import (
	crand "crypto/rand"
	"encoding/binary"
	"math/rand"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/scenario/script"
)

func TestScenarioCrashesAnywhereStillReachPR(t *testing.T) {
	t.Parallel()
	crashAnywhereStillReachPR(t, worldNew(t))
}

//declscope:shared
func crashAnywhereStillReachPR(t *testing.T, w *world) {
	w.leaseMS = 1500
	pick := crashRandom(t)
	steps := []domain.StepID{domain.StepIntake, domain.StepDesign, domain.StepImplement, domain.StepReview, domain.StepAccept, domain.StepRetro}
	order := pick.Perm(len(steps))
	w.rule(string(steps[order[0]]), script.DoCrash, 1)
	w.rule(string(steps[order[1]]), script.DoCrash, 1)
	w.rule(string(steps[order[2]]), script.DoHang, 1)
	kills := []int{2 + pick.Intn(4), 7 + pick.Intn(4)}
	t.Logf("落とす: エージェント %s・%s、固まる %s、ランナーは %d 回目と %d 回目の起動の後", steps[order[0]], steps[order[1]], steps[order[2]], kills[0], kills[1])
	runner := w.startRunner(false)
	for _, k := range kills {
		w.until("偽のエージェントの起動の数", flowLimit, func() bool { return len(w.starts()) >= k || flowFinished(w)() })
		w.crashRunner(runner)
		runner = w.startRunner(false)
	}
	w.until("周が終わる", flowLimit, flowFinished(w))
	w.onePullRequest()
	w.noQuestion()
	if reaped := w.count(domain.RunEnded, func(e domain.Entry) bool { return e.Outcome() == domain.Reaped }); reaped < 3 {
		t.Fatalf("落とした実行が %d 件しか記録されていない（落ちる2件と固まる1件で3件以上のはず）", reaped)
	}
	crashNoOverlap(t, w)
	if code := w.haltRunner(runner); code != 0 {
		t.Fatalf("止めたランナーの終了コード %d", code)
	}
}

func crashNoOverlap(t *testing.T, w *world) {
	t.Helper()
	if w.lines(script.OverlapsFile) != 0 {
		t.Fatal("1つの作業の場所に生きたエージェントが2つ居た")
	}
}

func TestScenarioRunnerCrashLeavesOneWriterPerWorktree(t *testing.T) {
	t.Parallel()
	crashLeavesOneWriterPerWorktree(t, worldNew(t))
}

//declscope:shared
func crashLeavesOneWriterPerWorktree(t *testing.T, w *world) {
	w.rule(string(domain.StepDesign), script.DoHang, 1)
	first := w.startRunner(false)
	w.until("design のエージェントが固まって生きている", flowLimit, func() bool {
		return len(w.briefs(domain.StepDesign)) == 1 && len(w.liveAgents()) > 0
	})
	hung := w.liveAgents()
	w.crashRunner(first)
	if len(w.liveAgents()) == 0 {
		t.Fatal("ランナーを落としたら子も消えた（子を生かしたまま落とす筋書きにならない）")
	}
	a, b := w.startRunner(false), w.startRunner(false)
	w.until("2つのランナーの片方が終わる", 30*time.Second, func() bool {
		_, doneA := w.exitCode(a)
		_, doneB := w.exitCode(b)
		return doneA || doneB
	})
	var survivor *exec.Cmd
	for _, pair := range [][2]*exec.Cmd{{a, b}, {b, a}} {
		if code, done := w.exitCode(pair[0]); done {
			if code != standinLockedExit {
				t.Fatalf("後から来たランナーの終了コードが %d（%d のはず）", code, standinLockedExit)
			}
			survivor = pair[1]
		}
	}
	if _, done := w.exitCode(survivor); done {
		t.Fatal("2つのランナーがどちらも終わった")
	}
	w.until("周が終わる", flowLimit, flowFinished(w))
	w.onePullRequest()
	crashNoOverlap(t, w)
	for _, pid := range hung {
		if syscall.Kill(pid, 0) == nil {
			t.Fatalf("落ちたランナーの子 %d が、起こし直した後も生きている", pid)
		}
	}
	if code := w.haltRunner(survivor); code != 0 {
		t.Fatalf("止めたランナーの終了コード %d", code)
	}
}

func TestScenarioPublishCrashLeavesOnePR(t *testing.T) {
	t.Parallel()
	for _, at := range []string{"push", "pr"} {
		at := at
		t.Run(at, func(t *testing.T) {
			t.Parallel()
			w := worldNew(t)
			w.script.Publish = []script.PublishRule{{On: []int{1}, At: at}}
			w.saveScript()
			runner := w.startRunner(false)
			w.until("周が終わる", flowLimit, flowFinished(w))
			w.onePullRequest()
			if n := w.lines(script.KillsFile); n != 1 {
				t.Fatalf("出し口が包みを落とした回数が %d（1回のはず）", n)
			}
			if n := w.lines(script.PublishesFile); n < 1 || n > 2 {
				t.Fatalf("出し口を %d 回呼んだ（落ちた1回と、PR がまだ見えないときの呼び直しの1回まで）", n)
			}
			crashSameRestart(t, w, domain.StepPublish)
			if code := w.haltRunner(runner); code != 0 {
				t.Fatalf("止めたランナーの終了コード %d", code)
			}
		})
	}
}

func TestScenarioCheckCrashRestartsLikeAnAgent(t *testing.T) {
	t.Parallel()
	w := worldNew(t)
	w.rule(string(domain.StepCheck), script.DoCrash, 1)
	runner := w.startRunner(false)
	w.until("周が終わる", flowLimit, flowFinished(w))
	w.onePullRequest()
	crashSameRestart(t, w, domain.StepCheck)
	if code := w.haltRunner(runner); code != 0 {
		t.Fatalf("止めたランナーの終了コード %d", code)
	}
}

//declscope:shared
func crashSameRestart(t *testing.T, w *world, id domain.StepID) {
	t.Helper()
	ends := 0
	for _, e := range w.entries() {
		if e.Kind() == domain.RunEnded && e.Run().Step() == id && e.Lane() == flowThemeLane {
			ends++
			if ends == 1 && (e.Outcome() != domain.Reaped || e.Reason() != domain.NoReply) {
				t.Fatalf("落ちた %s の実行の終わりが %s・%s（reaped・no_reply のはず）", id, e.Outcome(), e.Reason())
			}
			if ends == 2 && (e.Decision() != domain.GatePass || e.Run().Attempt() != 2) {
				t.Fatalf("起こし直した %s が2回目の試行で通っていない: %s・%d", id, e.Decision(), e.Run().Attempt())
			}
		}
	}
	if ends != 2 {
		t.Fatalf("%s の実行の終わりが %d 行（落ちた1行と通った1行のはず）", id, ends)
	}
}

func TestScenarioBrokenRecordLineIsSetAside(t *testing.T) {
	t.Parallel()
	crashBrokenRecordLineIsSetAside(t, worldNew(t))
}

//declscope:shared
func crashBrokenRecordLineIsSetAside(t *testing.T, w *world) {
	runner := w.startRunner(false)
	w.until("design が通る", flowLimit, func() bool { return w.passed(flowThemeLane, domain.StepDesign) != nil })
	w.crashRunner(runner)
	broken := "{\"format\":2,\"kind\":\"issued\n" + `{"format":1,"kind":"spawned","lane":"theme-1","at":"2026-01-01T00:00:00Z","token":999,"pgid":1,"started_at":"x"}` + "\n"
	crashAppend(t, w.sys.recordPath(w), broken)
	runner = w.startRunner(false)
	w.crashRunnerAfter(runner, func() bool { return w.count(domain.EscalatedKind, nil) > 0 })
	runner = w.startRunner(false)
	w.until("周が終わる", flowLimit, flowFinished(w))
	w.onePullRequest()
	set := w.count(domain.EscalatedKind, func(e domain.Entry) bool { return e.Cause() == domain.UnreadableLines })
	if set != 1 {
		t.Fatalf("読めない行を寄せたエスカレーションが %d 枚（1枚のはず）", set)
	}
	for _, e := range w.entries() {
		if e.Cause() == domain.UnreadableLines && (e.Count() != 2 || e.Lane() != "") {
			t.Fatalf("寄せた行の数が %d・レーン %q（2・ループ全体のはず）", e.Count(), e.Lane())
		}
	}
	aside, err := os.ReadFile(w.sys.recordPath(w) + ".unreadable")
	if err != nil || strings.Count(string(aside), "\n") != 2 {
		t.Fatalf("寄せた先に2行が無い: %v %q", err, aside)
	}
	if code := w.haltRunner(runner); code != 0 {
		t.Fatalf("止めたランナーの終了コード %d", code)
	}
}

func (w *world) crashRunnerAfter(cmd *exec.Cmd, ready func() bool) {
	w.until("ランナーを落とす前の条件", flowLimit, ready)
	w.crashRunner(cmd)
}

func crashAppend(t *testing.T, path, text string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = f.Close() // WHY: 書いた後の閉じる誤りは筋書きに響かない
	}()
	if _, err := f.WriteString(text); err != nil {
		t.Fatal(err)
	}
}

func crashRandom(t *testing.T) *rand.Rand {
	t.Helper()
	var raw [8]byte
	if _, err := crand.Read(raw[:]); err != nil {
		t.Fatal(err)
	}
	seed := int64(binary.LittleEndian.Uint64(raw[:]) >> 1)
	if v := os.Getenv("SCENARIO_SEED"); v != "" {
		parsed, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			t.Fatalf("SCENARIO_SEED が数でない: %v", err)
		}
		seed = parsed
	}
	t.Logf("種 SCENARIO_SEED=%d", seed)
	return rand.New(rand.NewSource(seed))
}

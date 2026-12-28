//declscope:core

package enginecli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/settings"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/oslock"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/recordfile"
)

func writeConfig(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	reports := filepath.Join(dir, "reports")
	body := "reports-dir: " + reports + "\nproject-dir: " + filepath.Join(dir, "proj") + "\nworktrees-dir: " + filepath.Join(dir, "wt") +
		"\nrounds: 2\nthemes-per-round: 1\n"
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path, filepath.Join(reports, "harness")
}

func call(t *testing.T, f func([]string, *bytes.Buffer, *bytes.Buffer) int, args ...string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := f(args, &out, &errOut)
	return code, out.String(), errOut.String()
}

func start(args []string, o, e *bytes.Buffer) int   { return Start(args, o, e) }
func status(args []string, o, e *bytes.Buffer) int  { return Status(args, o, e) }
func answer(args []string, o, e *bytes.Buffer) int  { return Answer(args, o, e) }
func metrics(args []string, o, e *bytes.Buffer) int { return Metrics(args, o, e) }

func TestStartOpensTheGoEngineOnlyOnce(t *testing.T) {
	config, loop := writeConfig(t)
	if code, _, errOut := call(t, start, "--config", config); code != exitOK {
		t.Fatalf("始められない %d %s", code, errOut)
	}
	entries, err := recordfile.NewRecordReader(settings.Record(loop)).Entries()
	if err != nil || len(entries) != 1 || entries[0].Kind() != domain.LoopStarted || entries[0].Rounds() != 2 || entries[0].ConfigDigest() == "" {
		t.Fatalf("頭の行 %v %v", entries, err)
	}
	if _, err := os.Stat(settings.Pinned(loop)); err != nil {
		t.Fatalf("設定の写しが無い: %v", err)
	}
	if code, _, _ := call(t, start, "--config", config); code == exitOK {
		t.Fatal("2度始めた")
	}
	got, e, ok, err := Open(config)
	if err != nil || !ok || e == nil || got != loop {
		t.Fatalf("ランナーが Go のエンジンで開けない %q %v %v", got, ok, err)
	}
}

func TestALoopStoppedBetweenItsCopyAndItsRecordCanStartAgain(t *testing.T) {
	config, loop := writeConfig(t)
	if err := os.MkdirAll(loop, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(settings.Pinned(loop), []byte("途中まで書いた写し"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := call(t, start, "--config", config); code != exitOK {
		t.Fatalf("記録の無いループを始められない %d %s", code, errOut)
	}
	want, err := os.ReadFile(config)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(settings.Pinned(loop)); err != nil || !bytes.Equal(got, want) {
		t.Fatalf("途中の写しが残った %v %s", err, got)
	}
}

func TestALoopThatAnotherRunnerIsStartingIsLeftAlone(t *testing.T) {
	config, loop := writeConfig(t)
	path := oslock.RunnerLock(loop)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	other, err := oslock.TryLock(path)
	if err != nil {
		t.Fatal(err)
	}
	code, _, _ := call(t, start, "--config", config)
	if _, err := os.Stat(settings.Pinned(loop)); code == exitOK || err == nil {
		t.Fatalf("ほかのランナーが始めている間に、写しを書いた %d", code)
	}
	if err := other.Close(); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := call(t, start, "--config", config); code != exitOK {
		t.Fatalf("ロックが外れた後も始められない %d %s", code, errOut)
	}
}

func TestALoopNotStartedOrWithoutItsFoldersIsRefused(t *testing.T) {
	config, _ := writeConfig(t)
	if _, _, ok, err := Open(config); ok || err == nil {
		t.Fatalf("始めていないループを開いた %v %v", ok, err)
	}
	bare := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(bare, []byte("rounds: 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, ok, err := Open(bare); ok || err == nil {
		t.Fatalf("要るキーの無い設定を黙って通した %v %v", ok, err)
	}
}

func TestStatusOfALoopNotStartedSaysHowToStartIt(t *testing.T) {
	config, _ := writeConfig(t)
	code, out, errOut := call(t, status, "--config", config)
	if code != exitOK || !strings.Contains(out, "loopctl runner --config "+config) || strings.Contains(out, "resume") {
		t.Fatalf("始めていないループで、始め方を言わない %d %s %s", code, out, errOut)
	}
}

func TestStatusMetricsAndAnswerReadOnlyTheRecord(t *testing.T) {
	config, loop := writeConfig(t)
	if code, _, errOut := call(t, start, "--config", config); code != exitOK {
		t.Fatal(errOut)
	}
	code, out, errOut := call(t, status, "--config", config, "--json")
	var view statusView
	if code != exitOK || json.Unmarshal([]byte(out), &view) != nil || len(view.Lanes) != 1 || view.Lanes[0].Lane != "r1" || view.Lanes[0].Next != "intake" {
		t.Fatalf("状態 %d %s %s", code, out, errOut)
	}
	code, out, _ = call(t, metrics, "--config", config)
	for _, id := range []string{"N1", "N2", "N3", "N4", "N5", "N6", "N7", "N8", "N9", "N10"} {
		if code != exitOK || !strings.Contains(out, "| "+id+" |") {
			t.Fatalf("数字の表に %s が無い: %s", id, out)
		}
	}
	if code, _, _ := call(t, answer, "--config", config, "--lane", "r1", "--question", "q", "--choice", "a"); code == exitOK {
		t.Fatal("答えを待っていないレーンに答えを書いた")
	}
	store := recordfile.NewRecordFile(settings.Record(loop), func() domain.Instant { return 5 }, nil)
	stamp := domain.NewStamp(10, 1, "r1", 1)
	run := domain.NewRun(domain.StepIntake, domain.NewTarget("", ""), 1)
	asked, err := domain.NewJudgedEntry(stamp, run, domain.GateAsk, false, "{}")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range []domain.Entry{domain.NewIssuedEntry(stamp, run, 100), asked.WithUsage(domain.NewMissingUsage("x"))} {
		if _, err := store.Append(e); err != nil {
			t.Fatal(err)
		}
	}
	if code, _, errOut := call(t, answer, "--config", config, "--lane", "r1", "--question", "q", "--choice", "a", "--text", "はい"); code != exitOK {
		t.Fatalf("答えを書けない %s", errOut)
	}
	rec, err := store.Load()
	if err != nil || rec.Lane("r1").State() != domain.Pending || !rec.Lane("r1").Answer() {
		t.Fatalf("答えの後のレーン %s %v", rec.Lane("r1").State(), err)
	}
}

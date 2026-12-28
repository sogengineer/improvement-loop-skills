//declscope:core

package enginecli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/engine"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/settings"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/recordfile"
)

func steeringCall(args []string, o, e *bytes.Buffer) int { return Steer(args, o, e) }

func TestSteerWritesOneLineAndLeavesTheLaneAsItWas(t *testing.T) {
	config, loop := writeConfig(t)
	if code, _, errOut := call(t, start, "--config", config); code != exitOK {
		t.Fatal(errOut)
	}
	store := recordfile.NewRecordFile(settings.Record(loop), func() domain.Instant { return 5 }, nil)
	stamp, run := domain.NewStamp(10, 1, "r1", 1), domain.NewRun(domain.StepIntake, domain.NewTarget("", ""), 1)
	adopted, err := domain.NewJudgedEntry(stamp, run, domain.GatePass, false, `{"intake":{"requests":[{"id":"q1","source":"human","verdict":"adopt","theme":"t"}]}}`)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range []domain.Entry{domain.NewIssuedEntry(stamp, run, 100), adopted.WithUsage(domain.NewMissingUsage("x"))} {
		if _, err := store.Append(e); err != nil {
			t.Fatal(err)
		}
	}
	const text = "1行目\n2行目"
	if code, _, errOut := call(t, steeringCall, "--config", config, "--lane", "r1/t", "--text", text); code != exitOK {
		t.Fatalf("送れない: %s", errOut)
	}
	code, _, errOut := call(t, steeringCall, "--config", config, "--lane", "r1/x", "--text", text)
	if code != exitError || !strings.Contains(errOut, string(engine.SteerUnknown)) || !strings.Contains(errOut, steerWhy[engine.SteerUnknown]) {
		t.Fatalf("無いテーマの断り: %d %s", code, errOut)
	}
	if code, _, _ := call(t, steeringCall, "--config", config, "--text", text); code != exitUsage {
		t.Fatalf("レーンの無い呼び方の終了コード %d", code)
	}
	entries, err := store.Entries()
	if err != nil || len(entries) != 4 {
		t.Fatalf("記録の行が %d（4行のはず）: %v", len(entries), err)
	}
	if last := entries[3]; last.Kind() != domain.Steered || last.Note() != text || last.Round() != 1 || last.Lane() != "r1/t" {
		t.Fatalf("書いた行: %+v", last)
	}
	rec, _ := domain.FoldRecord(entries)
	if l := rec.Lane("r1/t"); l.State() != domain.Pending || l.Token() != 0 {
		t.Fatalf("指定でレーンが動いた: %s %d", l.State(), l.Token())
	}
}

func TestEverySteeringRefusalIsExplained(t *testing.T) {
	for _, r := range []engine.SteerRefusal{engine.SteerUnknown, engine.SteerEmpty, engine.SteerLong, engine.SteerFull, engine.SteerPublishing, engine.SteerClosed, engine.SteerOldRunner} {
		if steerWhy[r] == "" {
			t.Errorf("断り %s に文が無い", r)
		}
	}
}

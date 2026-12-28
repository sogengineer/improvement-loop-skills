//declscope:core

package enginecli

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/settings"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/recordfile"
)

const oldFormatRecord = `{"format":1,"kind":"booted","at":"2026-12-01T00:00:00Z"}
{"format":1,"kind":"issued","lane":"r1","at":"2026-12-01T00:00:01Z","token":1,"run_id":"r1-intake-1","round":1,"lease_until":"2026-12-01T01:00:00Z"}
{"format":1,"kind":"run_ended","lane":"r1","at":"2026-12-01T00:00:02Z","token":1,"outcome":"answer_wait","reason":"reply_recorded"}
`

func TestAnOldFormatLoopIsNeverRewritten(t *testing.T) {
	config, loop := writeConfig(t)
	path := settings.Record(loop)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(oldFormatRecord), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, f := range map[string]func([]string, *bytes.Buffer, *bytes.Buffer) int{"answer": answer, "start": start, "status": status, "metrics": metrics} {
		args := []string{"--config", config}
		if name == "answer" {
			args = append(args, "--lane", "r1", "--question", "q1", "--choice", "yes")
		}
		code, _, errOut := call(t, f, args...)
		if code == exitOK || !strings.Contains(errOut, "古い形") {
			t.Errorf("%s が古い形のループを断らない・古い形と言わない: %d %q", name, code, errOut)
		}
		if got, err := os.ReadFile(path); err != nil || string(got) != oldFormatRecord {
			t.Fatalf("%s が古い形の記録を書き換えた: %q", name, got)
		}
		if _, err := os.Stat(path + ".unreadable"); err == nil {
			t.Fatalf("%s が古い形の行を寄せた", name)
		}
		if _, err := os.Stat(settings.Pinned(loop)); err == nil {
			t.Fatalf("%s が古い形のループに設定の写しを置いた", name)
		}
	}
	if got, e, ok, err := Open(config); got != loop || e != nil || ok || !errors.Is(err, recordfile.ErrRecordOtherFormat) {
		t.Fatalf("ランナーに古い形のループの場所を返さない: %q %v %v", got, ok, err)
	}
}

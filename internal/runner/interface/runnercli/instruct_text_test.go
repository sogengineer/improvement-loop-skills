//declscope:core

package runnercli

import (
	"bytes"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/runner/infrastructure/clock"
)

func TestTheWordsOfThePersonGoIntoTheRecordWithTheInstruction(t *testing.T) {
	for _, c := range []struct {
		args []string
		code int
		note string
	}{
		{[]string{"--config=x", "--lane=r1/t", "--text=- 古い控えを消す処理は外す", "retry"}, exitOK, "- 古い控えを消す処理は外す"},
		{[]string{"--config=x", "--lane=r1/t", "retry"}, exitOK, ""},
		{[]string{"--config=x", "--lane=r1/u", "--text=止まっていないレーンへの指示", "retry"}, exitError, ""},
	} {
		l, err := openLoop(t.TempDir(), clock.NewClock())
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range []domain.Entry{domain.NewLoopStartedEntry(1, "go-2", "digest", 1), domain.NewEscalatedEntry(domain.NewStamp(2, 1, "r1/t", 0), domain.EscalationCauses()[0], "", 1)} {
			if _, err := l.record.Append(e); err != nil {
				t.Fatal(err)
			}
		}
		o, err := parse(c.args)
		if err != nil {
			t.Fatal(err)
		}
		var said bytes.Buffer
		if code := instruct(o, l, &said); code != c.code {
			t.Fatalf("%v: 終了コード %d（%s）", c.args, code, said.String())
		}
		rec, err := l.record.Entries()
		if err != nil {
			t.Fatal(err)
		}
		var kept []domain.Entry
		for _, e := range rec {
			if e.Kind() == domain.InstructionKind {
				kept = append(kept, e)
			}
		}
		if (len(kept) == 1) != (c.code == exitOK) || len(kept) == 1 && kept[0].Note() != c.note {
			t.Errorf("%v: 記録 %+v", c.args, kept)
		}
	}
}

//go:build unix

//declscope:namespace store

package recordfile_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/recordfile"
)

func TestARecordHeadedByAnotherFormatIsLeftAlone(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		format := rapid.SampledFrom([]int{1, recordfile.LineFormat + 1}).Draw(t, "format")
		body := fmt.Sprintf("{壊れた頭\n{\"format\":%d,\"kind\":\"booted\",\"at\":\"2026-12-01T00:00:00Z\"}\n", format)
		for i := rapid.IntRange(0, 3).Draw(t, "lines"); i > 0; i-- {
			body += `{"format":2,"kind":"booted","at":"2026-12-01T00:00:00Z"}` + "\n"
		}
		path := filepath.Join(os.TempDir(), fmt.Sprintf("other-format-%d.jsonl", rapid.Int64().Draw(t, "name")))
		defer func() {
			_ = os.Remove(path)           // WHY: 試験の後片付け。消せなくても次の試験は別の名を使う
			_ = os.Remove(path + ".lock") // WHY: 試験の後片付け。ロックのファイルも同じ
		}()
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		store := recordfile.NewRecordFile(path, storeNow, nil)
		_, loadErr := store.Load()
		_, appendErr := store.Append(domain.NewBootedEntry(storeAt, false))
		_, entriesErr := store.Entries()
		_, readErr := recordfile.NewRecordReader(path).Entries()
		for _, err := range []error{loadErr, appendErr, entriesErr, readErr} {
			if !errors.Is(err, recordfile.ErrRecordOtherFormat) {
				t.Fatalf("頭が版 %d の記録を断らない: %v", format, err)
			}
		}
		if got, err := os.ReadFile(path); err != nil || string(got) != body {
			t.Fatalf("頭が版 %d の記録を書き換えた: %q", format, got)
		}
		if _, err := os.Stat(path + ".unreadable"); err == nil {
			t.Fatalf("頭が版 %d の記録の行を寄せた", format)
		}
	})
}

package recordfile_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/recordfile"
)

func TestAnOldFormatRecordIsRefusedInBothLanguages(t *testing.T) {
	path := filepath.Join(t.TempDir(), "record.jsonl")
	if err := os.WriteFile(path, []byte(`{"format":1}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := recordfile.NewRecordReader(path).Entries()
	if !errors.Is(err, recordfile.ErrRecordOtherFormat) {
		t.Fatalf("古い形の記録を断らない: %v", err)
	}
	languageSpoken(t, message.FromError(err), "古い形のループで、この版では進めない（記録には何も書かない）: 記録の形の版 1（この版は 2）",
		"this loop uses an old format that this version cannot run (nothing is written to the record): record format version 1 (this version uses 2)")
}

func languageSpoken(t *testing.T, text message.Text, ja, en string) {
	t.Helper()
	if text.In(message.Japanese) != ja || text.In(message.English) != en {
		t.Errorf("%q・%q（期待 %q・%q）", text.In(message.Japanese), text.In(message.English), ja, en)
	}
}

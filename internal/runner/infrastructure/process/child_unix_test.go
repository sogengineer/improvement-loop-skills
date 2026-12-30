//go:build unix

//declscope:namespace child

package process

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

func TestChildUsageCountsEachMessageOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "out")
	body := `{"type":"assistant","message":{"id":"m1","usage":{"input_tokens":10,"output_tokens":5,"cache_read_input_tokens":100}}}
{"type":"assistant","message":{"id":"m1","usage":{"input_tokens":10,"output_tokens":5,"cache_read_input_tokens":100}}}
{"type":"assistant","message":{"id":"m2","usage":{"cache_creation_input_tokens":7}}}
{"type":"result","usage":{"input_tokens":999}}
読めない行
`
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := childUsage(path, message.Japanese); got.Input() != 10 || got.Output() != 5 || got.Cache() != 107 || got.Missing() != "" {
		t.Fatalf("トークンが %d %d %d（期待 10 5 107）", got.Input(), got.Output(), got.Cache())
	}
	if childUsage(filepath.Join(t.TempDir(), "none"), message.Japanese).Missing() == "" {
		t.Fatal("無いファイルで取れない訳にならない")
	}
}

func TestChildTailKeepsTheLastWords(t *testing.T) {
	path := filepath.Join(t.TempDir(), "out")
	last := "出し口が終わった: bun: not found"
	if err := os.WriteFile(path, []byte(strings.Repeat("検査の出力\n", 200)+last+"\n\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := childTail(path); !strings.HasSuffix(got, last) || len([]rune(got)) != childTailRunes || !utf8.ValidString(got) {
		t.Fatalf("末尾が違う（%d字）: %q", len([]rune(got)), got)
	}
	if got := childTail(filepath.Join(t.TempDir(), "none")); got != "" {
		t.Fatalf("無いファイルで字が出た: %q", got)
	}
}

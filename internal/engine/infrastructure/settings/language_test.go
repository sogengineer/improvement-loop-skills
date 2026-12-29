//declscope:core

package settings

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

func TestALoopWithoutALanguageStaysJapaneseAndAnUnknownOneIsRefused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	for line, want := range map[string]message.Language{
		"": message.Japanese, "language:\n": message.Japanese, "language: ja\n": message.Japanese,
		"language: en\n": message.English, "language: en-US\n": message.English, "language: 英語\n": "", "language: fr\n": "",
	} {
		if err := os.WriteFile(path, []byte("reports-dir: /r\nproject-dir: /p\n"+line), 0o600); err != nil {
			t.Fatal(err)
		}
		if s, err := Read(path); s.Language != want || (err == nil) != (want != "") {
			t.Errorf("%q: %q %v", line, s.Language, err)
		}
	}
}

package settings

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTheImplementCheckCommandIsReadTrimmedAndOptional(t *testing.T) {
	for _, c := range []struct{ line, want string }{
		{"", ""},
		{"implement-check-command: ''\n", ""},
		{"implement-check-command: '  make rules  '\n", "make rules"},
	} {
		path := filepath.Join(t.TempDir(), "config.yaml")
		if err := os.WriteFile(path, []byte("reports-dir: /r\nproject-dir: /p\n"+c.line), 0o600); err != nil {
			t.Fatal(err)
		}
		s, err := Read(path)
		if err != nil || s.ImplementCheck != c.want {
			t.Errorf("%q: %q %v", c.line, s.ImplementCheck, err)
		}
	}
}

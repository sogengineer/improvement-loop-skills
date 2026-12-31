package settings

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTheBudgetCommandIsReadTrimmedAndOptional(t *testing.T) {
	for _, c := range []struct{ line, want string }{
		{"", ""},
		{"budget-command: ''\n", ""},
		{"budget-command: '  make budget  '\n", "make budget"},
	} {
		path := filepath.Join(t.TempDir(), "config.yaml")
		if err := os.WriteFile(path, []byte("reports-dir: /r\nproject-dir: /p\n"+c.line), 0o600); err != nil {
			t.Fatal(err)
		}
		s, err := Read(path)
		if err != nil || s.BudgetCommand != c.want {
			t.Errorf("%q: %q %v", c.line, s.BudgetCommand, err)
		}
	}
}

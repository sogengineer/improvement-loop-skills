package settings

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTheFormalCheckIsOffUnlessAutoAndRefusesOtherValues(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	read := func(harness string) (Settings, error) {
		if err := os.WriteFile(path, []byte("reports-dir: /r\nproject-dir: /p\n"+harness), 0o600); err != nil {
			t.Fatal(err)
		}
		return Read(path)
	}
	for harness, want := range map[string]bool{
		"":                                   false,
		"harness:\n  baseline-check: true\n": false,
		"harness:\n  formal-check:\n":        false,
		"harness:\n  formal-check: off\n":    false,
		"harness:\n  formal-check: auto\n":   true,
	} {
		if s, err := read(harness); err != nil || s.FormalCheck != want {
			t.Errorf("%q の形式検証が %v（期待 %v）: %v", harness, s.FormalCheck, want, err)
		}
	}
	for _, bad := range []string{"on", "true", "always", "1", "[auto]"} {
		_, err := read("harness:\n  formal-check: " + bad + "\n")
		if err == nil {
			t.Errorf("%s を断らない", bad)
			continue
		}
		t.Log(err)
	}
}

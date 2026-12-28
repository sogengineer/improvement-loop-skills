//declscope:core

package settings

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTheCheckConcurrencyDefaultsToOneAndRefusesWhatIsNotAPositiveInteger(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	read := func(harness string) (Settings, error) {
		if err := os.WriteFile(path, []byte("reports-dir: /r\nproject-dir: /p\n"+harness), 0o600); err != nil {
			t.Fatal(err)
		}
		return Read(path)
	}
	for harness, want := range map[string]int{
		"":                                   1,
		"harness:\n  baseline-check: true\n": 1,
		"harness:\n  check-concurrency:\n":   1,
		"harness:\n  check-concurrency: 3\n": 3,
	} {
		if s, err := read(harness); err != nil || s.CheckSlots != want {
			t.Errorf("%q の同時実行数が %d（期待 %d）: %v", harness, s.CheckSlots, want, err)
		}
	}
	for _, bad := range []string{"0", "-2", "many", "1.5", "[2]", "18446744073709551615"} {
		s, err := read("harness:\n  check-concurrency: " + bad + "\n")
		if err == nil {
			t.Errorf("%s を断らず、同時実行数 %d で始める", bad, s.CheckSlots)
		}
		t.Log(err)
	}
}

//declscope:namespace size

package settings

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"pgregory.net/rapid"
)

func sizeRead(t *testing.T, harness string) (Settings, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("reports-dir: /r\nproject-dir: /p\n"+harness), 0o600); err != nil {
		t.Fatal(err)
	}
	return Read(path)
}

func TestTheMinimumFreeSpaceDefaultsToTwentyGigabytesAndRefusesWhatIsNotASize(t *testing.T) {
	for harness, want := range map[string]int64{
		"":                                    20_000_000_000,
		"harness:\n  baseline-check: true\n":  20_000_000_000,
		"harness:\n  min-free-space:\n":       20_000_000_000,
		"harness:\n  min-free-space: 1.5tb\n": 1_500_000_000_000,
		"harness:\n  min-free-space: 0\n":     0,
	} {
		if s, err := sizeRead(t, harness); err != nil || s.MinFree != want {
			t.Errorf("%q の下限が %d（期待 %d）: %v", harness, s.MinFree, want, err)
		}
	}
	for _, bad := range []string{"50", "-1", "-5GB", "1.5", "many", "GB", "20 GiB", "20GB以上", "true", "[20GB]", "99999999999TB"} {
		s, err := sizeRead(t, "harness:\n  min-free-space: "+bad+"\n")
		if err == nil {
			t.Errorf("%s を断らず、下限 %d で始める", bad, s.MinFree)
		}
		t.Log(err)
	}
}

func TestAWrittenSizeIsReadInPowersOfAThousand(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		n := rapid.Int64Range(0, 9000).Draw(rt, "n")
		unit := rapid.IntRange(0, 4).Draw(rt, "unit")
		want := n
		for i := 0; i < unit; i++ {
			want *= 1000
		}
		got, err := sizeOf(fmt.Sprintf("%d%s", n, []string{"B", "KB", "MB", "GB", "TB"}[unit]))
		if err != nil || got != want {
			rt.Fatalf("%d（単位 %d）を %d と読んだ（期待 %d）: %v", n, unit, got, want, err)
		}
	})
}

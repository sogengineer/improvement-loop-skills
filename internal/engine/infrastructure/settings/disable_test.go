//declscope:core

package settings

import (
	"os"
	"path/filepath"
	"testing"
)

// WHY: harness.disable で外せるのは成長施策だけ。候補の洗い出しを外す・書き違えた名を黙って読み飛ばすと、受け箱が空の周が何も作らずに閉じる
func TestDisableTakesOnlyGrowthAndCountsTheInbox(t *testing.T) {
	dir := t.TempDir()
	read := func(extra string) (Settings, error) {
		path := filepath.Join(dir, "config.yaml")
		if err := os.WriteFile(path, []byte("reports-dir: /r\nproject-dir: /p\n"+extra), 0o600); err != nil {
			t.Fatal(err)
		}
		return Read(path)
	}
	if s, err := read("harness:\n  disable: [growth]\n"); err != nil || !s.NoGrowth {
		t.Fatalf("成長施策を外せない: %+v %v", s.NoGrowth, err)
	}
	if s, err := read("harness:\n  disable: []\n"); err != nil || s.NoGrowth {
		t.Fatalf("空の disable で成長施策を外した: %v", err)
	}
	if _, err := read("harness:\n  disable: [candidates]\n"); err == nil {
		t.Fatal("候補の洗い出しを外す設定を通した")
	}
	inbox := filepath.Join(dir, "requests")
	if n := Inbox(inbox); n != 0 {
		t.Fatalf("無い受け箱を %d 件と読んだ", n)
	}
	for _, name := range []string{"a.md", "b.txt", ".DS_Store"} {
		if err := os.MkdirAll(inbox, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(inbox, name), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if n := Inbox(inbox); n != 2 {
		t.Fatalf("受け箱を %d 件と読んだ（隠しファイルを除いて2件）", n)
	}
}

//declscope:namespace format

package binary

import (
	"os"
	"path/filepath"
	"testing"
)

func TestKeepCopiesOnce(t *testing.T) {
	dir := t.TempDir()
	self := filepath.Join(dir, "self")
	if err := os.WriteFile(self, []byte("v1"), 0o700); err != nil {
		t.Fatal(err)
	}
	formats := filepath.Join(dir, "formats")
	if err := KeepFormat(formats, self, 1); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(self, []byte("v2"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := KeepFormat(formats, self, 1); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(FormatPath(formats, 1))
	if err != nil || string(got) != "v1" {
		t.Fatalf("写しが %q %v（期待 v1）", got, err)
	}
}

//declscope:namespace watch

package binary

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWatchSeesAReplacedFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "loopctl")
	if err := os.WriteFile(path, []byte("v1"), 0o700); err != nil {
		t.Fatal(err)
	}
	w, err := NewWatch(path)
	if err != nil {
		t.Fatal(err)
	}
	if w.Replaced() {
		t.Fatal("置き換えていないのに置き換わった")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if w.Replaced() {
		t.Fatal("無いときに置き換わったとした")
	}
	next := path + ".new"
	if err := os.WriteFile(next, []byte("v2"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(next, path); err != nil {
		t.Fatal(err)
	}
	if !w.Replaced() {
		t.Fatal("置き換えたのに分からない")
	}
}

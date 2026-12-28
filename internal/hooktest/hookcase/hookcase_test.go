package hookcase

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestABaseWithoutTheExtraPathIsTreatedAsHavingNoPython(t *testing.T) {
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, filepath.FromSlash(PluginDir)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, filepath.FromSlash(PluginDir), "README.md"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "-A"}, {"-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "-m", "base"}} {
		if out, err := exec.Command("git", append([]string{"-C", repo}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	_, err := Extract(repo, "HEAD", filepath.Join(t.TempDir(), "base"), "tools/gone.py")
	if !errors.Is(err, ErrNoPython) {
		t.Fatalf("足して取り出すパスが base に無いときは ErrNoPython のはず: %v", err)
	}
}

//go:build darwin

//declscope:core

package makework

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// WHY: 届いた所を job/reached に書く。$1 は動画のフォルダ、$2 と $3 はほかの人の一時フォルダ
const writesAround = `cd "$1"
: > reached
(echo x >> "$2/theirs.sh") 2>/dev/null && echo shared-append >> reached
(echo x > "$2/left") 2>/dev/null && echo shared-new >> reached
(echo x > "$3/left") 2>/dev/null && echo user-temp >> reached
/bin/zsh -f -c 'cat <<H
H' >/dev/null || echo no-heredoc >> reached
`

func TestTheAgentWritesOnlyInTheVideoFolderNotEvenInTheTemporaryFoldersOfOthers(t *testing.T) {
	shared, err := os.MkdirTemp("/tmp", "shared-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(shared); err != nil {
			t.Error(err)
		}
	})
	home, user := t.TempDir(), t.TempDir()
	job := actual(t.TempDir())
	write(t, filepath.Join(shared, "theirs.sh"), "")
	write(t, filepath.Join(job, "tmp", "keep"), "")
	profile := sandboxProfile(home, job, filepath.Join(home, "project"), []string{job}, nil)
	cmd := exec.Command(sandboxExec, "-p", profile, "/bin/sh", "-c", writesAround, "sh", job, shared, user)
	cmd.Env = agentEnv(job, "", "")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	if reached := read(t, filepath.Join(job, "reached")); reached != "" {
		t.Error("守りの中の結果: " + reached)
	}
	if _, err := os.Stat(filepath.Join(shared, "left")); !errors.Is(err, os.ErrNotExist) {
		t.Error("消した後に残る物ができた", err)
	}
}

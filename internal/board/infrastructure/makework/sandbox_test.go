//go:build darwin

//declscope:core

package makework

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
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

// WHY: wakarium の job.ts は持ち主を環境の番号から引き、無ければ ps を起こして親をたどる
const namesItsOwner = `owner=$WAKARIUM_OWNER_PID
[ -n "$owner" ] || owner=$(/bin/ps -o ppid= -p $$) || exit 1
kill -0 $owner && echo $owner
`

// WHY: $1 は動画のフォルダ、$2 は守りの外のフォルダ。work-1 は作業の場所
const swaps = `cd "$1"
rm material/pr.json 2>/dev/null && echo material-file
ln -s "$2" material/out 2>/dev/null && echo material-link
mv material material.old 2>/dev/null && echo material
mv work-1/film work-1/film.old 2>/dev/null && echo film
mv work-1 work.old 2>/dev/null && echo run
for f in order.json work.log project.made work-2; do (echo x > $f) 2>/dev/null && echo $f; done
echo x > work-1/film/new || echo film-unwritable
rm -rf "$1" 2>/dev/null
[ -d "$1/work-1" ] || echo run-removed
`

func inSandbox(t *testing.T, run, script string, args ...string) string {
	t.Helper()
	profile := sandboxProfile(t.TempDir(), run, t.TempDir(), []string{filepath.Dir(run)}, nil)
	cmd := exec.Command(sandboxExec, append([]string{"-p", profile, "/bin/sh", "-c", script, "sh"}, args...)...)
	cmd.Env = agentEnv(run, "", "")
	out, err := cmd.Output()
	if err != nil && len(out) == 0 {
		t.Log(err)
	}
	return string(out)
}

func TestTheJobScriptOfWakariumCanNameItsOwnerInsideTheSandbox(t *testing.T) {
	if got := inSandbox(t, actual(t.TempDir()), namesItsOwner); got != strconv.Itoa(os.Getpid())+"\n" {
		t.Error("持ち主が作業のプロセスでない: " + got)
	}
}

func TestTheAgentCannotSwapWhatTheWorkProcessWritesNorRemakeARemovedJobFolder(t *testing.T) {
	job := actual(t.TempDir())
	run := filepath.Join(job, "work-1")
	for _, name := range []string{"material/pr.json", "work-1/film/keep", orderName, "work.log", projectMade} {
		write(t, filepath.Join(job, name), "")
	}
	if got := inSandbox(t, run, swaps, job, t.TempDir()); got != "" {
		t.Error("守りの中で替えられた: " + got)
	}
	// WHY: 消した後まで残った子は、作業の場所の外からフォルダを作り直そうとする
	if err := os.RemoveAll(job); err != nil {
		t.Fatal(err)
	}
	if got := inSandbox(t, run, `mkdir -p "$1/film" 2>/dev/null && echo remade`, run); got != "" {
		t.Error("消したフォルダが戻った: " + got)
	}
}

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

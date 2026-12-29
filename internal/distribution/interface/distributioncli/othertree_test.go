//declscope:core

package distributioncli

import (
	"path/filepath"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/settings"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/recordfile"
)

func (w machine) gitConfig() string {
	w.t.Helper()
	return get(w.t, filepath.Join(w.project, ".git", "config"))
}

func (w machine) initialized() {
	w.t.Helper()
	if code, out, errOut := w.run("", "init", "--yes"); code != 0 {
		w.t.Fatalf("%d %s %s", code, out, errOut)
	}
}

func started(t *testing.T, config string) bool {
	t.Helper()
	s, err := settings.Read(config)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := recordfile.NewRecordReader(settings.Record(s.Loop)).Entries()
	if err != nil {
		t.Fatal(err)
	}
	return len(entries) > 0
}

func TestAValueThatLooksLikeAConfigStartsNothing(t *testing.T) {
	w, other := newMachine(t), newMachine(t)
	w.initialized()
	other.initialized()
	t.Setenv("HOME", w.home)
	_, code, errOut := w.complete("runner", "--config", w.config(1), "--text", "--config="+other.config(1))
	if code != 0 || !started(t, w.config(1)) || started(t, other.config(1)) {
		t.Fatalf("別のループを始めた %d %s", code, errOut)
	}
}

func TestAMistypedRunnerCommandIsRefusedAndStartsNothing(t *testing.T) {
	w := newMachine(t)
	w.initialized()
	code, _, errOut := w.run("", "runner", "stauts")
	contains(t, errOut, "loopctl runner に stauts は無い")
	if code != 2 || started(t, w.config(1)) {
		t.Fatalf("打ち間違いで始めた %d", code)
	}
}

func TestTheGitVariablesOfAnotherRepositoryAreIgnored(t *testing.T) {
	w, other := newMachine(t), newMachine(t)
	before := other.gitConfig()
	w.vars = []string{"GIT_DIR=" + filepath.Join(other.project, ".git"), "GIT_WORK_TREE=" + other.project}
	w.initialized()
	s, err := settings.Read(w.config(1))
	if err != nil || s.Project != w.project {
		t.Fatalf("別のリポジトリの設定を作った %q %v", s.Project, err)
	}
	contains(t, w.gitConfig(), w.config(1))
	if other.gitConfig() != before {
		t.Fatalf("別のリポジトリに書いた\n%s", other.gitConfig())
	}
}

func TestInitInAnotherCloneLeavesTheFirstCloneAlone(t *testing.T) {
	w := newMachine(t)
	w.initialized()
	before := w.gitConfig()
	clone := w
	clone.project = filepath.Join(filepath.Dir(w.project), "second")
	w.git("clone", "-q", w.project, clone.project)
	clone.git("remote", "set-url", "origin", "git@github.com:you/my-app.git")
	if code, out, errOut := clone.run("", "init", "--yes", "--from", w.config(1)); code != 0 {
		t.Fatalf("%d %s %s", code, out, errOut)
	}
	s, err := settings.Read(w.config(2))
	if err != nil || s.Project != clone.project {
		t.Fatalf("前の clone を指したまま %q %v", s.Project, err)
	}
	contains(t, clone.gitConfig(), w.config(2))
	if w.gitConfig() != before {
		t.Fatalf("前の clone に書いた\n%s", w.gitConfig())
	}
}

func TestInitKeepsAProjectFolderThatIsAnotherWorktree(t *testing.T) {
	w := newMachine(t)
	w.initialized()
	tree := filepath.Join(filepath.Dir(w.project), "main-only")
	w.git("worktree", "add", "-q", "--detach", tree)
	w.git("config", "--local", "improvement-loop.config", w.config(9))
	put(t, w.config(9), "repo: you/my-app\nproject-dir: "+tree+"\nmain-branch: main\nreports-dir: "+filepath.Dir(w.config(9))+
		"\nworktrees-dir: "+filepath.Join(w.home, "wt")+"\nworktree-prefix: my-app-\ncheck-command: make check\nrounds: 1\n", 0o600)
	code, out, errOut := w.run("", "init", "--yes", "--check", "make ci")
	if code != 0 {
		t.Fatalf("%d %s %s", code, out, errOut)
	}
	contains(t, out, "回す量: 1周\n")
	if s, err := settings.Read(w.config(9)); err != nil || s.Project != tree || s.CheckCommand != "make ci" {
		t.Fatalf("選んだ worktree を外した %q %q %v", s.Project, s.CheckCommand, err)
	}
}

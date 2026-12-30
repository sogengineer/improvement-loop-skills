//go:build unix

//declscope:namespace real

package scenario

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

const realInitTrouble = "読み取りに失敗したとき、理由が分からない"

// WHY: insteadOf は remote get-url の答えまで書き換え、init が GitHub の名を読めなくなる
const realInitSSH = `#!/bin/sh
if [ "$1" = git@github.com ]; then
	case "$2" in
	"git-upload-pack 'owner/name.git'") exec git upload-pack '@ORIGIN@' ;;
	"git-receive-pack 'owner/name.git'") exec git receive-pack '@ORIGIN@' ;;
	esac
fi
echo "偽の ssh が知らない相手: $*" >&2
exit 1
`

const realInitCodex = `#!/bin/sh
printf '%s\n' "$*" >> '@CALLS@'
exit 1
`

type realInitSystem struct{ realSystem }

func (s realInitSystem) command(w *world, args ...string) *exec.Cmd {
	cmd := s.realSystem.command(w, args...)
	cmd.Dir = w.project
	return cmd
}

func (s realInitSystem) runner(w *world, _ bool) *exec.Cmd {
	return s.command(w, "runner", "--poll", "200ms")
}

func (s realInitSystem) instruct(w *world, _, instruction string) {
	w.t.Helper()
	s.output(w, "runner", "instruct", instruction)
}

func (s realInitSystem) output(w *world, args ...string) string {
	w.t.Helper()
	out, err := s.command(w, args...).CombinedOutput()
	if err != nil {
		w.t.Fatalf("loopctl %v: %v\n%s", args, err, out)
	}
	return string(out)
}

// WHY: codex の偽物を消すだけだと、PATH の後ろの本物が呼ばれる
func realInitFake(w *world, name, body string) string {
	w.t.Helper()
	path := filepath.Join(w.root, "bin", name)
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		w.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o700); err != nil {
		w.t.Fatal(err)
	}
	return path
}

func realInitInbox(w *world, dir string) string {
	w.t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		w.t.Fatal(err)
	}
	var all []byte
	for _, e := range entries {
		raw, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			w.t.Fatal(err)
		}
		all = append(all, raw...)
	}
	return string(all)
}

func TestScenarioRealInitThenRequestThenRunnerOpensOnePullRequest(t *testing.T) {
	t.Parallel()
	w := worldNew(t)
	home, calls := filepath.Join(w.root, "home"), filepath.Join(w.root, "codex-calls")
	if err := os.MkdirAll(home, 0o700); err != nil {
		t.Fatal(err)
	}
	// WHY: GIT_SSH_COMMAND が途中で落ちても本物の ssh が呼ばれないよう、PATH の ssh も同じ偽物にする
	ssh := realInitFake(w, "ssh", strings.ReplaceAll(realInitSSH, "@ORIGIN@", w.origin))
	realInitFake(w, "codex", strings.ReplaceAll(realInitCodex, "@CALLS@", calls))
	bin := realLoopctl(t)
	if err := os.Symlink(bin, filepath.Join(w.root, "bin", realRunner)); err != nil {
		t.Fatal(err)
	}
	w.env = append(w.env, "HOME="+home, "XDG_CONFIG_HOME="+home, "XDG_CACHE_HOME="+home,
		"GIT_SSH_COMMAND='"+ssh+"'", "GIT_SSH_VARIANT=simple", "TMPDIR="+t.TempDir())
	if err := os.WriteFile(filepath.Join(w.project, "Makefile"), []byte("check:\n\tcheck\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	w.git(w.project, "add", "Makefile")
	w.git(w.project, "commit", "-q", "-m", "検査の目標を足す")
	w.git(w.project, "push", "-q", "origin", "HEAD:main")
	w.git(w.project, "remote", "set-url", "origin", "git@github.com:owner/name.git")
	w.loop = filepath.Join(home, "agent-reports", "name-1")
	sys := realInitSystem{realSystem{bin: bin, config: filepath.Join(w.loop, "config.yaml")}}
	w.sys = sys
	t.Cleanup(func() {
		if t.Failed() {
			realDump(w)
		}
	})

	t.Log("$ loopctl init --yes\n" + sys.output(w, "init", "--yes"))
	config, err := os.ReadFile(sys.config)
	if err != nil || strings.Contains(string(config), "second-opinion-command") || !strings.Contains(string(config), "\ncheck-command: make check\n") ||
		!strings.Contains(string(config), "\n  formal-check: auto\n") {
		t.Fatalf("init の設定が無いか、検査を Makefile から選ばないか、形式検証を auto にしないか、つながっていない codex を独立レビューに書いた: %v\n%s", err, config)
	}
	t.Log("$ loopctl request\n" + sys.output(w, "request", realInitTrouble))
	runner := w.startRunner(false)
	w.until("PR が出る", flowLimit, func() bool { return len(w.pullRequests()) > 0 })
	sys.output(w, "status")
	if code := w.haltRunner(runner); code != 0 {
		t.Fatalf("止めたランナーの終了コード %d\n%s", code, w.tail())
	}
	said, err := os.ReadFile(filepath.Join(w.root, "runner.out"))
	if err != nil {
		t.Fatal(err)
	}
	t.Log("$ loopctl runner --poll 200ms\n" + string(said))

	if prs := w.pullRequests(); len(prs) != 1 || !prs[0].Draft || prs[0].Base != "main" {
		t.Fatalf("PR が main 向けの draft 1本でない: %+v", prs)
	}
	inbox := filepath.Join(w.loop, "requests")
	if briefs := w.briefs(domain.StepIntake); len(briefs) == 0 || !strings.Contains(briefs[0], "人の要求の受け箱: "+inbox+"\n") {
		t.Fatalf("要求の採否の依頼文が %s を受け箱にしていない: %q", inbox, briefs)
	}
	if placed := realInitInbox(w, inbox); !strings.Contains(placed, realInitTrouble) {
		t.Fatalf("依頼文が指す受け箱に、置いた困りごとの題が無い: %q", placed)
	}
	if len(w.briefs(domain.StepReview)) == 0 {
		t.Fatal("独立レビューのエージェントが起きていない")
	}
	for _, s := range w.starts() {
		if s.Name != "claude" {
			t.Fatalf("ステップ %s を %s が受け持った", s.Step, s.Name)
		}
	}
	asked, err := os.ReadFile(calls)
	if err != nil {
		t.Fatalf("init が codex のつながりを聞いていない: %v", err)
	}
	for _, line := range strings.Split(strings.TrimSpace(string(asked)), "\n") {
		if line != "login status" {
			t.Fatalf("codex を login status のほかで起こした: %q", line)
		}
	}
}

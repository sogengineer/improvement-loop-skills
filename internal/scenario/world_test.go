//go:build unix

//declscope:namespace world

package scenario

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/publish"
	"github.com/sogengineer/improvement-loop-skills/internal/scenario/script"
)

const (
	worldRepo     = "owner/name"
	worldIdentity = "fake"
	worldWaitStep = 50 * time.Millisecond
	//declscope:shared
	worldTheme = "quick-save"
	//declscope:shared
	worldBranch = "feature/" + worldTheme
	//declscope:shared
	worldDenied = "Bash(rm -rf build)"
)

//declscope:shared
type world struct {
	t       *testing.T
	sys     loopSystem
	root    string
	project string
	origin  string
	loop    string
	//declscope:private
	scratch string
	//declscope:private
	bin string
	//declscope:private
	scriptPath string
	script     script.Script
	leaseMS    int64
	branch     string
	env        []string
	//declscope:private
	runners []*exec.Cmd
	//declscope:private
	codes map[int]int
}

//declscope:shared
func worldNew(t *testing.T) *world {
	t.Helper()
	if testing.Short() {
		t.Skip("通しの筋書きは -short では回さない")
	}
	return worldBuild(t)
}

// WHY: PR の書き換えの試験が worldNew を呼ぶと -short で飛び、守りが黙って消える
//
//declscope:shared
func worldBuild(t *testing.T) *world {
	t.Helper()
	root := t.TempDir()
	w := &world{t: t, sys: standinSystem{}, root: root, project: filepath.Join(root, "project"), origin: filepath.Join(root, "origin.git"),
		loop: filepath.Join(root, "loop"), scratch: filepath.Join(root, "scratch"), bin: filepath.Join(root, "bin"),
		scriptPath: filepath.Join(root, "script.json"), codes: map[int]int{}, branch: worldBranch}
	for _, dir := range []string{w.loop, w.scratch, w.bin} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	w.env = append(worldBaseEnv(), "PATH="+w.bin+string(os.PathListSeparator)+os.Getenv("PATH"), script.Env+"="+w.scriptPath,
		"GIT_AUTHOR_NAME="+worldIdentity, "GIT_AUTHOR_EMAIL=fake@example.invalid", "GIT_COMMITTER_NAME="+worldIdentity,
		"GIT_COMMITTER_EMAIL=fake@example.invalid", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
	t.Cleanup(w.stopAll)
	w.makeRepository()
	w.placeFakes()
	w.script = script.Script{Scratch: w.scratch, Repo: worldRepo, Theme: worldTheme, Denied: worldDenied}
	w.saveScript()
	return w
}

// WHY: 外の GIT_DIR などが残ると、試験の git が実行者の本物のリポジトリを書き換える
func worldBaseEnv() []string {
	var out []string
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, script.Env+"=") || strings.HasPrefix(kv, "GIT_") || strings.HasPrefix(kv, "LOOP_") || strings.HasPrefix(kv, "PATH=") {
			continue
		}
		out = append(out, kv)
	}
	return out
}

//declscope:shared
func (w *world) git(dir string, args ...string) string {
	w.t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = w.env
	out, err := cmd.CombinedOutput()
	if err != nil {
		w.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (w *world) makeRepository() {
	w.git(w.root, "init", "-q", "--bare", "-b", "main", w.origin)
	w.git(w.root, "clone", "-q", w.origin, w.project)
	for name, body := range map[string]string{"src/save.ts": "a\nb\nc\n", "AGENTS.md": "# 決まり\n"} {
		path := filepath.Join(w.project, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			w.t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			w.t.Fatal(err)
		}
	}
	w.git(w.project, "add", "-A")
	w.git(w.project, "commit", "-q", "-m", "はじめ")
	w.git(w.project, "push", "-q", "origin", "HEAD:main")
}

// WHY: 偽物の名前が本物と違うと、PATH の本物の claude や gh が呼ばれる
func (w *world) placeFakes() {
	for name, pkg := range map[string]string{"claude": "fakeagent", "claude-headless": "fakeagent", "codex": "fakeagent",
		"check": "fakeagent", "gh": "fakegithub", "publish": "fakegithub"} {
		if err := os.Symlink(mainFakes[pkg], filepath.Join(w.bin, name)); err != nil {
			w.t.Fatal(err)
		}
	}
}

// WHY: 出し口を偽物に向けないと、実行者の出し口で本物の GitHub に PR が出る
//
//declscope:shared
func (w *world) publisher(worktree string) wrap.PublishPort {
	w.t.Helper()
	outlet := filepath.Join(w.root, "publish.sh")
	if err := os.WriteFile(outlet, []byte("exec '"+filepath.Join(w.bin, "publish")+"' \"$@\"\n"), 0o600); err != nil {
		w.t.Fatal(err)
	}
	return publish.NewPublisher(filepath.Join(w.bin, "gh"), outlet, worktree, "main", w.env)
}

//declscope:shared
func (w *world) saveScript() {
	raw, err := json.Marshal(w.script)
	if err != nil {
		w.t.Fatal(err)
	}
	if err := script.Replace(w.scriptPath, raw); err != nil {
		w.t.Fatal(err)
	}
}

//declscope:shared
func (w *world) rule(step, do string, on ...int) {
	w.script.Rules = append(w.script.Rules, script.Rule{Step: step, Do: do, On: on})
	w.saveScript()
}

//declscope:shared
func (w *world) require(caps ...capability) {
	w.t.Helper()
	for _, c := range caps {
		if !w.sys.has(c) {
			w.t.Skipf("系 %s は %s を持たない（波2で本物の系に差し替えると回る）", w.sys.name(), c)
		}
	}
}

//declscope:shared
func (w *world) startRunner(resume bool) *exec.Cmd {
	w.t.Helper()
	cmd := w.sys.runner(w, resume)
	log, err := os.OpenFile(filepath.Join(w.root, "runner.out"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		w.t.Fatal(err)
	}
	defer func() {
		_ = log.Close() // WHY: 子が同じファイルを持ち続ける。親の側を閉じる誤りは子に響かない
	}()
	cmd.Stdout, cmd.Stderr = log, log
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		w.t.Fatal(err)
	}
	w.runners = append(w.runners, cmd)
	return cmd
}

//declscope:shared
func (w *world) crashRunner(cmd *exec.Cmd) {
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) // WHY: もう居なければ ESRCH。下で回収する
	w.waitExit(cmd, 30*time.Second)
}

// WHY: 回収できるのは1回だけなので、終了コードを控えないと2回目は終わっていないと見える
//
//declscope:shared
func (w *world) exitCode(cmd *exec.Cmd) (int, bool) {
	if code, ok := w.codes[cmd.Process.Pid]; ok {
		return code, true
	}
	var ws syscall.WaitStatus
	got, err := syscall.Wait4(cmd.Process.Pid, &ws, syscall.WNOHANG, nil)
	if err != nil || got != cmd.Process.Pid {
		return 0, false
	}
	code := ws.ExitStatus()
	if ws.Signaled() {
		code = -int(ws.Signal())
	}
	w.codes[cmd.Process.Pid] = code
	return code, true
}

//declscope:shared
func (w *world) waitExit(cmd *exec.Cmd, limit time.Duration) int {
	w.t.Helper()
	for waited := time.Duration(0); waited < limit; waited += worldWaitStep {
		if code, ok := w.exitCode(cmd); ok {
			return code
		}
		time.Sleep(worldWaitStep)
	}
	w.t.Fatalf("ランナー %d が %s のうちに終わらない", cmd.Process.Pid, limit)
	return -1
}

//declscope:shared
func (w *world) haltRunner(cmd *exec.Cmd) int {
	w.t.Helper()
	w.sys.instruct(w, "", "halt")
	return w.waitExit(cmd, 30*time.Second)
}

//declscope:shared
func (w *world) until(what string, limit time.Duration, ready func() bool) {
	w.t.Helper()
	for waited := time.Duration(0); !ready(); waited += worldWaitStep {
		if waited > limit {
			w.t.Fatalf("%s が %s の待ちのうちに起きない\n%s", what, limit, w.tail())
		}
		time.Sleep(worldWaitStep)
	}
}

//declscope:shared
func (w *world) tail() string {
	out, _ := os.ReadFile(filepath.Join(w.root, "runner.out")) // WHY: 無ければ空で出す
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	return strings.Join(lines[max(0, len(lines)-15):], "\n")
}

// WHY: 名前で止めると実行者の本物の claude まで止まるので、自分の組としるしのある pid だけを止める
func (w *world) stopAll() {
	for _, cmd := range w.runners {
		if _, done := w.exitCode(cmd); !done {
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) // WHY: 自分が起こしたランナーの組だけ。もう居なければ ESRCH
			var ws syscall.WaitStatus
			_, _ = syscall.Wait4(cmd.Process.Pid, &ws, 0, nil) // WHY: 回収だけが要る
		}
	}
	for _, g := range w.groups() {
		if worldPs(g.Pgid(), "lstart=") == g.StartedAt() {
			_ = syscall.Kill(-g.Pgid(), syscall.SIGKILL) // WHY: 始まりの時刻が合う自分の組だけ。もう居なければ ESRCH
		}
	}
	for _, pid := range w.liveAgents() {
		_ = syscall.Kill(pid, syscall.SIGKILL) // WHY: この筋書きのフォルダにしるしを置いた偽のエージェントだけ
	}
}

//declscope:shared
func worldPs(pid int, field string) string {
	cmd := exec.Command("ps", "-o", field, "-p", strconv.Itoa(pid))
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	out, _ := cmd.Output() // WHY: 居なければ空で、照らしが合わない
	return strings.TrimSpace(string(out))
}

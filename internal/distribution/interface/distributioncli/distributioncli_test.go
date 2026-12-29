//declscope:core

package distributioncli

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/settings"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/oslock"
)

var built string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "distributioncli-")
	if err != nil {
		panic(err)
	}
	built = filepath.Join(dir, "loopctl")
	out, err := exec.Command("go", "build", "-o", built, "github.com/sogengineer/improvement-loop-skills/cmd/loopctl").CombinedOutput()
	if err != nil {
		panic(fmt.Sprintf("組めない: %v %s", err, out))
	}
	code := m.Run()
	_ = os.RemoveAll(dir) // WHY: 一時のフォルダ。消せなくても試験の結果は変わらない
	os.Exit(code)
}

type machine struct {
	t                  *testing.T
	home, project, bin string
	loopctl, gitPath   string
	morePath           string
	vars               []string
}

func put(t *testing.T, path, body string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), mode); err != nil {
		t.Fatal(err)
	}
}

func get(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func newMachine(t *testing.T) machine {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	gitPath, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	w := machine{t: t, home: filepath.Join(root, "home"), project: filepath.Join(root, "my-app"), bin: filepath.Join(root, "bin"), gitPath: gitPath}
	w.loopctl = filepath.Join(root, "package", "loopctl")
	if err := os.MkdirAll(filepath.Dir(w.loopctl), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(built, w.loopctl); err != nil {
		put(t, w.loopctl, get(t, built), 0o700)
	}
	for _, dir := range []string{w.home, w.project} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(gitPath, w.tool("git", "")); err != nil && !errors.Is(err, os.ErrExist) {
		t.Fatal(err)
	}
	w.gh("WRITE")
	w.tool("claude", "exit 0")
	w.tool("codex", "exit 0")
	w.git("init", "-q", "-b", "main")
	w.git("remote", "add", "origin", "git@github.com:you/my-app.git")
	w.git("commit", "-q", "--allow-empty", "-m", "a")
	put(t, filepath.Join(w.project, "package.json"), `{"scripts":{"check":"x","build":"y"}}`, 0o600)
	put(t, filepath.Join(w.project, "package-lock.json"), `{}`, 0o600)
	return w
}

func (w machine) tool(name, script string) string {
	w.t.Helper()
	path := filepath.Join(w.bin, name)
	if script == "" {
		if err := os.MkdirAll(w.bin, 0o700); err != nil {
			w.t.Fatal(err)
		}
		return path
	}
	put(w.t, path, "#!/bin/sh\n"+script+"\n", 0o700)
	return path
}

func (w machine) gh(permission string) {
	w.tool("gh", `[ "$*" = "repo view https://github.com/you/my-app --json nameWithOwner,defaultBranchRef,description,viewerPermission" ] || exit 1
echo '{"nameWithOwner":"you/my-app","defaultBranchRef":{"name":"main"},"description":"家計簿のアプリ","viewerPermission":"`+permission+`"}'`)
}

func (w machine) setup(script string) {
	put(w.t, filepath.Join(filepath.Dir(w.loopctl), "loopctl-setup"), "#!/bin/sh\n"+script+"\n", 0o700)
}

func (w machine) env() []string {
	return append([]string{"HOME=" + w.home, "PATH=" + w.bin + ":/usr/bin:/bin" + w.morePath, "GIT_CONFIG_NOSYSTEM=1", "LC_ALL=ja_JP.UTF-8",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.invalid", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.invalid"}, w.vars...)
}

func (w machine) git(args ...string) {
	w.t.Helper()
	cmd := exec.Command(w.gitPath, args...)
	cmd.Dir, cmd.Env = w.project, w.env()
	if out, err := cmd.CombinedOutput(); err != nil {
		w.t.Fatalf("git %v: %v %s", args, err, out)
	}
}

func (w machine) run(stdin string, args ...string) (int, string, string) {
	w.t.Helper()
	cmd := exec.Command(w.loopctl, args...)
	cmd.Dir, cmd.Env, cmd.Stdin = w.project, w.env(), strings.NewReader(stdin)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err := cmd.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		w.t.Fatal(err)
	}
	return cmd.ProcessState.ExitCode(), out.String(), errOut.String()
}

func (w machine) config(n int) string {
	return filepath.Join(w.home, "agent-reports", fmt.Sprintf("my-app-%d", n), "config.yaml")
}

func (w machine) nothingMade() {
	w.t.Helper()
	if entries, err := os.ReadDir(w.home); err != nil || len(entries) != 0 {
		w.t.Fatalf("何か作った %v %v", entries, err)
	}
}

func contains(t *testing.T, text string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("%q が無い:\n%s", want, text)
		}
	}
}

func TestEnterCreatesTheConfig(t *testing.T) {
	w := newMachine(t)
	w.setup(`[ "$*" = "--lang=ja --check" ] && exit 3; [ "$*" = --lang=ja ] && echo 仕上げた`)
	code, out, errOut := w.run("\n", "init")
	if code != 0 {
		t.Fatalf("%d %s %s", code, out, errOut)
	}
	contains(t, out, "対象: you/my-app（main）  "+w.project, "準備: npm ci（package-lock.json から）", "検査: npm run check（package.json から）",
		"ビルド: npm run build（package.json から）", "独立レビュー: codex exec --sandbox read-only", "回す量: 3周（1周に2件まで）",
		"場所: ~/agent-reports/my-app-1", "入れる物: Claude Code のスキルとフック", "この内容で作りますか？ [Y/n]", "仕上げた",
		"できた: ~/agent-reports/my-app-1/config.yaml", "回す: npx improvement-loop runner")
	s, err := settings.Read(w.config(1))
	if err != nil || s.CheckCommand != "npm run check" || s.Review != "codex exec --sandbox read-only" {
		t.Fatalf("%+v %v", s, err)
	}
	contains(t, get(t, filepath.Join(w.home, ".config", "improvement-loop", "board.json")), filepath.Join(w.home, "agent-reports"))
	contains(t, get(t, filepath.Join(w.project, ".git", "config")), w.config(1))
}

func TestTheNextCommandsCanStillBeTypedAfterInit(t *testing.T) {
	for dir, want := range map[string]string{"lib": "回す: loopctl runner", "_npx/1/node_modules/.bin": "回す: npx improvement-loop runner"} {
		w := newMachine(t)
		on := filepath.Join(filepath.Dir(w.bin), dir)
		put(t, filepath.Join(on, "loopctl"), "#!/bin/sh\n", 0o700)
		w.morePath = ":" + on
		code, out, errOut := w.run("", "init", "--yes")
		if code != 0 {
			t.Fatalf("%d %s %s", code, out, errOut)
		}
		contains(t, out, want)
	}
}

func TestNoAsksTheCommandsAgainAndShowsThemOnceMore(t *testing.T) {
	w := newMachine(t)
	code, out, errOut := w.run("x\nn\n-\n-\nmake all\n-\n\n", "init")
	if code != 0 {
		t.Fatalf("%d %s %s", code, out, errOut)
	}
	contains(t, out, "準備のコマンド [npm ci]: ", "検査のコマンド [npm run check]: ", "検査は無しにできない", "ビルドのコマンド [npm run build]: ")
	if strings.Count(out, "この内容で作りますか") != 3 || strings.Contains(out, "入れる物") {
		t.Errorf("聞き直しの回数か、入れる物の行:\n%s", out)
	}
	s, err := settings.Read(w.config(1))
	if err != nil || s.PrepareCommand != "" || s.CheckCommand != "make all" || s.BuildCommand != "" || !s.BaselineCheck {
		t.Fatalf("%+v %v", s, err)
	}
}

func TestEndOfInputAsksForYesAndCreatesNothing(t *testing.T) {
	w := newMachine(t)
	code, _, errOut := w.run("", "init")
	if code != 2 {
		t.Fatalf("%d %s", code, errOut)
	}
	contains(t, errOut, "--yes")
	w.nothingMade()
}

func TestNoCheckCandidateIsAskedOrRefused(t *testing.T) {
	w := newMachine(t)
	put(t, filepath.Join(w.project, "package.json"), `{}`, 0o600)
	code, _, errOut := w.run("", "init", "--yes")
	if code != 2 {
		t.Fatalf("%d %s", code, errOut)
	}
	contains(t, errOut, "--check '<コマンド>'")
	w.nothingMade()
	code, out, errOut := w.run("\nmake check\n\n", "init")
	if code != 0 {
		t.Fatalf("%d %s %s", code, out, errOut)
	}
	contains(t, out, "検査のコマンドが見つからない。検査のコマンド: ", "検査: make check")
}

func TestRefusalsCreateNothing(t *testing.T) {
	w := newMachine(t)
	w.gh("READ")
	code, _, errOut := w.run("", "init", "--yes")
	contains(t, errOut, "書き込む権限が無い")
	if code != 1 {
		t.Fatal(code)
	}
	w.gh("ADMIN")
	w.setup(`[ "$2" = --check ] && exit 3; echo 失敗 >&2; exit 1`)
	code, _, errOut = w.run("", "init", "--yes")
	contains(t, errOut, "仕上げが失敗した")
	if code != 1 {
		t.Fatal(code)
	}
	w.nothingMade()
}

func TestASecondInitInheritsThePreviousConfigAndRefusesWhileItsRunnerRuns(t *testing.T) {
	w := newMachine(t)
	if code, out, errOut := w.run("", "init", "--yes"); code != 0 {
		t.Fatalf("%d %s %s", code, out, errOut)
	}
	put(t, w.config(1), get(t, w.config(1))+"# 足したコメント\nuser-persona: 家族\n", 0o600)
	if code, _, errOut := w.run("", "start"); code != 0 {
		t.Fatalf("%d %s", code, errOut)
	}
	code, out, errOut := w.run("", "init", "--yes", "--check", "make ci")
	if code != 0 {
		t.Fatalf("%d %s %s", code, out, errOut)
	}
	contains(t, out, "前の設定を引き継ぐ: ~/agent-reports/my-app-1/config.yaml", "検査: make ci\n", "場所: ~/agent-reports/my-app-2", "前のループがまだ途中")
	contains(t, get(t, w.config(2)), "# 足したコメント", "user-persona: 家族", "check-command: make ci")
	lock := oslock.RunnerLock(filepath.Join(filepath.Dir(w.config(2)), "harness"))
	put(t, lock, "", 0o600)
	held, err := oslock.Hold(lock)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = held.Close() }() // WHY: 試験の終わりに外せなくても、プロセスの終わりで外れる
	code, _, errOut = w.run("", "init", "--yes")
	contains(t, errOut, "loopctl runner instruct --config "+w.config(2)+" halt で止めて")
	if code != 1 {
		t.Fatal(code)
	}
}

func TestRequestGoesToTheInboxBeforeAndAfterTheStart(t *testing.T) {
	w := newMachine(t)
	code, _, errOut := w.run("", "request", "読めない")
	contains(t, errOut, "loopctl init を流すか")
	if code != 2 {
		t.Fatal(code)
	}
	w.run("", "init", "--yes")
	code, out, errOut := w.run("", "request", "読めない\n理由が分からない")
	if code != 0 {
		t.Fatalf("%d %s", code, errOut)
	}
	contains(t, out, "受け箱に置いた: 読めない", "loopctl runner で回し始める")
	w.run("", "start")
	code, out, errOut = w.run("", "request", "もう1つ")
	if code != 0 || strings.Contains(out, "回し始める") {
		t.Fatalf("%d %s %s", code, out, errOut)
	}
	inbox, err := filepath.Glob(filepath.Join(filepath.Dir(w.config(1)), "requests", "*.md"))
	if err != nil || len(inbox) != 2 {
		t.Fatalf("受け箱 %v %v", inbox, err)
	}
	contains(t, get(t, inbox[0]), "# 読めない\n\n理由が分からない\n")
}

func TestSetupRunsTheNeighbourAndSaysWhenItIsMissing(t *testing.T) {
	w := newMachine(t)
	code, _, errOut := w.run("", "setup")
	contains(t, errOut, "ソースから組んだ物")
	if code != 1 {
		t.Fatal(code)
	}
	w.setup("cat; exit 7")
	code, out, _ := w.run("渡した", "setup")
	if code != 7 || out != "渡した" {
		t.Fatalf("%d %q", code, out)
	}
}

func (w machine) complete(args ...string) ([]string, int, string) {
	w.t.Helper()
	w.t.Setenv("LC_ALL", "ja_JP.UTF-8")
	before, err := os.Getwd()
	if err != nil {
		w.t.Fatal(err)
	}
	if err := os.Chdir(w.project); err != nil {
		w.t.Fatal(err)
	}
	defer func() {
		if err := os.Chdir(before); err != nil {
			w.t.Fatal(err)
		}
	}()
	var errOut bytes.Buffer
	out, code := Complete(args, &errOut)
	return out, code, errOut.String()
}

func TestOnlyACallThatRunsTheRunnerStartsTheLoop(t *testing.T) {
	cases := []struct {
		args   string
		starts bool
	}{
		{"runner --help", false}, {"runner -h", false}, {"runner --typo", false}, {"runner stauts", false}, {"runner status", false},
		{"runner resume", false}, {"runner service plist", false}, {"runner service uninstall", false}, {"status", false}, {"metrics", false},
		{"runner", true}, {"runner --theme-tries 3", true}, {"runner service install", true},
	}
	for _, c := range cases {
		w := newMachine(t)
		w.run("", "init", "--yes")
		t.Setenv("HOME", w.home)
		args := strings.Fields(c.args)
		out, code, errOut := w.complete(args...)
		if code != 0 || len(out) != len(args)+2 {
			t.Fatalf("%q: %d %q %s", c.args, code, out, errOut)
		}
		if got := started(t, w.config(1)); got != c.starts {
			t.Errorf("%q: 始めたか %v", c.args, got)
		}
		if said := strings.Contains(errOut, "ループを始めた"); said != (c.starts && !strings.Contains(c.args, "install")) {
			t.Errorf("%q: 文 %q", c.args, errOut)
		}
		if c.starts {
			if _, code, errOut := w.complete(args...); code != 0 || errOut != "" {
				t.Errorf("%q: 2回目 %d %q", c.args, code, errOut)
			}
		}
	}
}

func TestAGivenConfigIsKeptAndAMissingOneIsReported(t *testing.T) {
	w := newMachine(t)
	out, code, _ := w.complete("status", "--config", "/x")
	if code != 0 || strings.Join(out, " ") != "status --config /x" {
		t.Fatalf("%d %q", code, out)
	}
	w.git("config", "--local", "improvement-loop.config", "/gone/config.yaml")
	_, code, errOut := w.complete("status")
	contains(t, errOut, "設定 /gone/config.yaml が無い")
	if code != 2 {
		t.Fatal(code)
	}
}

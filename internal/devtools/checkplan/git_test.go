//declscope:core

package checkplan

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/platform/infrastructure/bounded"
)

func git(t *testing.T, root string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@e", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@e")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func repo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeFile(t, root, "a.txt", "a\n")
	writeFile(t, root, "spec/S.tla", "---- MODULE S ----\n")
	writeFile(t, root, "tools/check-plan.json", `{"groups":[],"checks":[],"table":{},"triggers":{}}`)
	git(t, root, "init", "-q", "-b", "main")
	git(t, root, "add", "-A")
	git(t, root, "commit", "-q", "-m", "base")
	return root
}

func TestChangedFilesIncludeEditsDeletionsAndNewFiles(t *testing.T) {
	root := repo(t)
	wt := NewGit(root)
	mb, ok := wt.mergeBase("main")
	if !ok || len(mb) < 7 {
		t.Fatalf("merge-base: %q %v", mb, ok)
	}
	if _, found := wt.mergeBase("nonexistent"); found {
		t.Fatal("無い基点に merge-base は無い")
	}
	writeFile(t, root, "a.txt", "changed\n")
	writeFile(t, root, "new/b.txt", "b\n")
	if err := os.Remove(filepath.Join(root, "spec", "S.tla")); err != nil {
		t.Fatal(err)
	}
	files, err := wt.changedFiles(mb)
	if err != nil || !slices.Equal(files, []string{"a.txt", "new/b.txt", "spec/S.tla"}) {
		t.Fatalf("%v %v", files, err)
	}
	if gone, err := wt.deletedFiles(mb); err != nil || !slices.Equal(gone, []string{"spec/S.tla"}) {
		t.Fatalf("消したファイルだけを返す: %v %v", gone, err)
	}
	if _, err := NewGit(t.TempDir()).changedFiles("HEAD"); err == nil {
		t.Fatal("git のフォルダでなければ差分を取れない")
	}
}

func TestListingsAndReads(t *testing.T) {
	root := repo(t)
	writeFile(t, root, "untracked.txt", "u\n")
	wt := NewGit(root)
	if specs, err := wt.SpecFiles(); err != nil || !slices.Equal(specs, []string{"spec/S.tla"}) {
		t.Fatalf("%v %v", specs, err)
	}
	if files, err := wt.Files(); err != nil || !slices.Contains(files, "untracked.txt") || !slices.Contains(files, "a.txt") {
		t.Fatalf("追跡している物と新しい物: %v %v", files, err)
	}
	if body, ok := wt.ReadWorking("a.txt"); !ok || string(body) != "a\n" {
		t.Fatalf("%q %v", body, ok)
	}
	if _, ok := wt.ReadWorking("spec"); ok {
		t.Fatal("フォルダは読めない")
	}
	mb, _ := wt.mergeBase("main")
	writeFile(t, root, "a.txt", "changed\n")
	if body, ok := wt.readAt(mb, "a.txt"); !ok || string(body) != "a\n" {
		t.Fatalf("基点の版を読む: %q %v", body, ok)
	}
	if _, ok := wt.readAt(mb, "untracked.txt"); ok {
		t.Fatal("基点に無い物は読めない")
	}
}

func TestBaseTableStates(t *testing.T) {
	root := repo(t)
	wt := NewGit(root)
	mb, _ := wt.mergeBase("main")
	if _, state := baseTable(wt, mb); state != baseReadable {
		t.Fatalf("読める表: %d", state)
	}
	writeFile(t, root, "tools/check-plan.json", `{"groups": 1}`)
	git(t, root, "commit", "-q", "-am", "bad shape")
	if _, state := baseTable(wt, "HEAD"); state != baseMalformed {
		t.Fatalf("形が違う表: %d", state)
	}
	writeFile(t, root, "tools/check-plan.json", `not json`)
	git(t, root, "commit", "-q", "-am", "not json")
	if _, state := baseTable(wt, "HEAD"); state != baseUnreadable {
		t.Fatalf("読めない表: %d", state)
	}
	if _, state := baseTable(wt, "nonexistent"); state != baseUnreadable {
		t.Fatalf("無い版: %d", state)
	}
}

func TestTreesChangeWithTheWorkingTreeAndLabelsMarkUncommittedChanges(t *testing.T) {
	root := repo(t)
	wt := NewGit(root)
	first, problem := wt.trees()
	if problem != "" || first.work == "" || first.work != first.head || first.index != first.head {
		t.Fatalf("%+v %s", first, problem)
	}
	if strings.Contains(wt.headLabel(), "未コミット") {
		t.Fatalf("きれいな木の版: %s", wt.headLabel())
	}
	writeFile(t, root, "new.txt", "n\n")
	second, _ := wt.trees()
	if second.work == first.work || second.head != first.head || !strings.Contains(wt.headLabel(), "＋未コミットの変更") {
		t.Fatalf("新しいファイルで作業ツリーの木が変わる: %+v", second)
	}
	if id, ok := wt.headID(); !ok || len(id) != 40 {
		t.Fatalf("%q", id)
	}
	if _, problem := NewGit(t.TempDir()).trees(); problem == "" {
		t.Fatal("git のフォルダでなければ木を取れない")
	}
}

func TestStoreDirIsUnderTheCommonGitFolder(t *testing.T) {
	if dir := storeDir(repo(t)); !strings.HasSuffix(dir, filepath.Join(".git", "check-plan-cache")) {
		t.Fatalf("%q", dir)
	}
	if dir := storeDir(t.TempDir()); dir != "" {
		t.Fatalf("git のフォルダでなければ置き場は無い: %q", dir)
	}
}

func TestChromeVersionAndItsRecordUseTheEnvironment(t *testing.T) {
	cache := t.TempDir()
	chrome := filepath.Join(t.TempDir(), "chrome")
	writeFile(t, filepath.Dir(chrome), "chrome", "#!/bin/sh\necho 'Fake Chrome 9.9'\necho second\n")
	if err := os.Chmod(chrome, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CACHE_HOME", cache)
	t.Setenv("CHROME_BIN", chrome)
	if v, ok := chromeVersion(); !ok || v != "Fake Chrome 9.9" {
		t.Fatalf("%q %v", v, ok)
	}
	if _, ok := recordedChrome(); ok {
		t.Fatal("まだ控えは無い")
	}
	if err := recordChrome("Fake Chrome 9.9"); err != nil {
		t.Fatal(err)
	}
	if body, err := os.ReadFile(filepath.Join(cache, "improvement-loop", "check-plan", "chrome-version")); err != nil || string(body) != "Fake Chrome 9.9\n" {
		t.Fatalf("控えの置き場と中身: %q %v", body, err)
	}
	if v, ok := recordedChrome(); !ok || v != "Fake Chrome 9.9" {
		t.Fatalf("%q %v", v, ok)
	}
}

func TestToolchainIsReadOnce(t *testing.T) {
	tools := hostToolchain()()
	if len(tools) != 4 || tools[0].([]any)[0] != "node" || tools[2].([]any)[0] != "go" || tools[2].([]any)[1] == nil ||
		tools[3].([]any)[0] != "go" || !strings.Contains(tools[3].([]any)[1].(string), `"GOFLAGS"`) {
		t.Fatalf("%+v", tools)
	}
}

func TestGoSourcesListTheGoFilesOfThePackageAndItsDependenciesInTheModule(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	files, err := goSources(root)("./internal/devtools/checkplan")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"go.mod", "go.sum", "internal/devtools/checkplan/table.go", "internal/devtools/tlacheck/dockertarget/dockertarget.go"} {
		if !slices.Contains(files, want) {
			t.Fatalf("%s が無い: %v", want, files)
		}
	}
	if !slices.IsSorted(files) || slices.Contains(files, "internal/devtools/checkplan/table_test.go") {
		t.Fatal("並びは決まった順で、テストのファイルは入れない")
	}
	if _, err := goSources(root)("./no/such/package"); err == nil {
		t.Fatal("無いパッケージは誤り")
	}
}

func TestCommandRunnerEchoesTheCommandAndReturnsTheExitCode(t *testing.T) {
	var out, errs bytes.Buffer
	run := commandRunner(t.TempDir(), &out, &errs)
	if code := run(command{Cwd: ".", Argv: []string{"sh", "-c", "echo out; echo err >&2; exit 5"}}, false); code != 5 {
		t.Fatalf("%d", code)
	}
	if !strings.HasPrefix(out.String(), "$ (.) sh -c echo out; echo err >&2; exit 5\n") || !strings.Contains(out.String(), "out\n") || errs.String() != "err\n" {
		t.Fatalf("%q %q", out.String(), errs.String())
	}
	if code := run(command{Cwd: ".", Argv: []string{"true"}}, false); code != 0 {
		t.Fatalf("%d", code)
	}
	out.Reset()
	if code := run(command{Cwd: ".", Argv: []string{"/nonexistent-binary"}}, false); code != exitNotStarted || !strings.Contains(out.String(), "起動できない") {
		t.Fatalf("%d %q", code, out.String())
	}
}

func TestCommandRunnerReturnsWhileAGrandchildStillHoldsTheOutput(t *testing.T) {
	var out, errs bytes.Buffer
	keptOut, keptErrs := (&transcript{}).tee(&out, &errs)
	root := t.TempDir()
	var wait time.Duration
	// WHY: 出力は閉じる前に写し切れるとは限らないので、孫の番号はファイルから読む
	run := commandRunner(root, keptOut, keptErrs, func(c *bounded.Cmd) { wait, c.WaitDelay = c.WaitDelay, time.Nanosecond })
	code := run(command{Cwd: ".", Argv: []string{"sh", "-c", "sleep 60 & echo $! > grandchild"}}, false)
	written, err := os.ReadFile(filepath.Join(root, "grandchild"))
	if err != nil || code != 0 || wait <= 0 {
		t.Fatalf("%d %v %v %q", code, wait, err, out.String())
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(written)))
	if err != nil {
		t.Fatal(err)
	}
	grandchild, err := os.FindProcess(pid)
	if err != nil || grandchild.Signal(syscall.Signal(0)) != nil {
		t.Fatalf("孫の終わりを待たずに戻る: %v", err)
	}
	if err := grandchild.Kill(); err != nil {
		t.Fatal(err)
	}
}

func TestSaveQuarantineReplacesTheRecordWithoutLeavingATemporaryFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "q.json")
	for _, body := range []string{"one", "two"} {
		if err := saveQuarantine(path, []byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "two" || countFiles(t, filepath.Dir(path)) != 1 {
		t.Fatalf("%q %v", got, err)
	}
}

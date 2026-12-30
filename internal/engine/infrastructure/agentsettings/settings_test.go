//declscope:core

package agentsettings

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/guardsettings"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/oslock"
)

const settingsRel = ".claude/settings.local.json"

func gitIn(t testing.TB, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = childEnv()
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v %s", args, err, out)
	}
	return string(out)
}

// WHY: 利用者の git の設定に左右されない本物のリポジトリ（main に1コミット）。親の git の場所の変数は子に渡さない
func makeRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git が無い")
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_AUTHOR_NAME", "t")
	t.Setenv("GIT_AUTHOR_EMAIL", "t@example.invalid")
	t.Setenv("GIT_COMMITTER_NAME", "t")
	t.Setenv("GIT_COMMITTER_EMAIL", "t@example.invalid")
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	main := filepath.Join(root, "project")
	if err := os.MkdirAll(main, 0o755); err != nil {
		t.Fatal(err)
	}
	gitIn(t, main, "init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(main, "README.md"), []byte("# t\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, main, "add", "README.md")
	gitIn(t, main, "commit", "-q", "-m", "init")
	return main
}

func readFile(t testing.TB, path string) []byte {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func testGateway() gateway {
	return gateway{claude: "claude", polls: 3, pollInterval: 10 * time.Millisecond}
}

func TestMainRootOfAWorktreeIsTheMainCheckoutAndParentGitVariablesDoNotRedirectIt(t *testing.T) {
	main := makeRepo(t)
	wt := filepath.Join(filepath.Dir(main), "wt-board")
	gitIn(t, main, "worktree", "add", "-q", "--detach", wt)
	other := makeRepo(t)
	t.Setenv("GIT_DIR", filepath.Join(other, ".git"))
	t.Setenv("GIT_WORK_TREE", other)
	g := testGateway()
	if got, ok := g.MainRoot(wt); !ok || got != main {
		t.Fatalf("worktree の本体 %q %v", got, ok)
	}
	if _, ok := g.MainRoot(t.TempDir()); ok {
		t.Fatal("git でないフォルダに本体を返した")
	}
	if _, ok := g.MainRoot(filepath.Join(main, "none")); ok {
		t.Fatal("無いフォルダに本体を返した")
	}
}

func TestKeepOutOfGitExcludesOnceAndRefusesTrackedAndNegatedFiles(t *testing.T) {
	main := makeRepo(t)
	g := testGateway()
	exclude := filepath.Join(main, ".git", "info", "exclude")
	if err := os.WriteFile(exclude, []byte("ignore-\xff"), 0o644); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := g.KeepOutOfGit(main, settingsRel); err != nil {
			t.Fatal(err)
		}
	}
	got := readFile(t, exclude)
	if string(got) != "ignore-\xff\n/.claude/settings.local.json\n" {
		t.Fatalf("除外のファイル %q（UTF-8 でない字を残し、2回足さない）", got)
	}
	if err := os.WriteFile(filepath.Join(main, ".gitignore"), []byte("!.claude/settings.local.json\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := g.KeepOutOfGit(main, settingsRel); !errors.Is(err, errNotExcluded) {
		t.Fatalf(".gitignore の否定を断らない: %v", err)
	}
	if err := os.Remove(filepath.Join(main, ".gitignore")); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(main, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(main, settingsRel), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, main, "add", "-f", settingsRel)
	if err := g.KeepOutOfGit(main, settingsRel); !errors.Is(err, errTracked) {
		t.Fatalf("追跡済みを断らない: %v", err)
	}
}

func TestChangeSettingsKeepsAWriteBySomeoneElseBetweenReadAndReplace(t *testing.T) {
	main := makeRepo(t)
	path, scratch := filepath.Join(main, settingsRel), filepath.Join(main, ".git")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"env": {"A": "1"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	var seen []map[string]any
	err := testGateway().ChangeSettings(path, scratch, func(now map[string]any) map[string]any {
		seen = append(seen, now)
		if len(seen) == 1 {
			if err := os.WriteFile(path, []byte(`{"env": {"A": "1", "KEEP": "2"}}`), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		now["added"] = true
		return now
	})
	if err != nil || len(seen) != 2 {
		t.Fatalf("読み直さずに置き換えた: %v %d", err, len(seen))
	}
	body := readFile(t, path)
	var data map[string]any
	if err := json.Unmarshal(body, &data); err != nil || data["env"].(map[string]any)["KEEP"] != "2" || data["added"] != true {
		t.Fatalf("ほかの書き手の項目が消えた: %s", body)
	}
	left, err := filepath.Glob(filepath.Join(main, ".claude", "*"))
	if err != nil || len(left) != 1 {
		t.Fatalf("一時のファイルが .claude に残った: %v", left)
	}
	tmps, err := filepath.Glob(filepath.Join(scratch, scratchPrefix+"*.json"))
	if err != nil || len(tmps) != 0 {
		t.Fatalf("一時のファイルが .git に残った: %v", tmps)
	}
}

func TestChangeSettingsGivesUpWhenOthersKeepRewriting(t *testing.T) {
	main := makeRepo(t)
	path := filepath.Join(main, settingsRel)
	n := 0
	err := testGateway().ChangeSettings(path, filepath.Join(main, ".git"), func(now map[string]any) map[string]any {
		n++
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(`{"n": `+string(rune('0'+n))+`}`), 0o644); err != nil {
			t.Fatal(err)
		}
		return map[string]any{"x": true}
	})
	if !errors.Is(err, errGaveUp) || n != changeAttempts {
		t.Fatalf("%v %d", err, n)
	}
}

func TestLockWaitHasALimitAndNothingIsWritten(t *testing.T) {
	main := makeRepo(t)
	scratch, path := filepath.Join(main, ".git"), filepath.Join(main, settingsRel)
	held, err := oslock.Hold(filepath.Join(scratch, lockName))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := held.Close(); err != nil {
			t.Error(err)
		}
	})
	g := testGateway()
	changed := false
	err1 := g.ChangeSettings(path, scratch, func(map[string]any) map[string]any { changed = true; return map[string]any{"x": 1} })
	err2 := g.WithFreshRead(path, scratch, func(map[string]any) { changed = true })
	if changed || !errors.Is(err1, errLockTimeout) || !errors.Is(err2, errLockTimeout) {
		t.Fatalf("ロックを待たずに進んだ・誤りが違う: %v %v", err1, err2)
	}
	if _, err := os.Stat(path); err == nil {
		t.Fatal("ロックが取れないのに書いた")
	}
}

func TestReadSettingsRefusesDuplicateKeysAndNonObjectsAndKeepsNumbers(t *testing.T) {
	dir := t.TempDir()
	g := testGateway()
	cases := map[string]string{"dup": `{"env": {"KEEP": "1"}, "env": {"B": "2"}}`, "nested dup": `{"a": {"x": 1, "x": 2}}`, "array": `[1]`,
		"broken": `{"a":`, "tail": `{} x`, "empty": ``}
	for name, body := range cases {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := g.ReadSettings(path); err == nil {
			t.Errorf("%s を断らない", name)
		}
	}
	if _, err := g.ReadSettings(filepath.Join(dir, "dup")); !errors.Is(err, errDuplicateKeys) {
		t.Errorf("同じ鍵の断りの種類が違う %v", err)
	}
	if data, err := g.ReadSettings(filepath.Join(dir, "missing")); err != nil || len(data) != 0 {
		t.Errorf("無いファイルは空の設定: %v %v", data, err)
	}
	big, raw := filepath.Join(dir, "big"), `{"n": 12345678901234567890, "f": 1.50, "s": "<&>é"}`
	if err := os.WriteFile(big, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	data, err := g.ReadSettings(big)
	if err != nil {
		t.Fatal(err)
	}
	body, err := encode(data)
	if err != nil || !bytes.Contains(body, []byte(`"n": 12345678901234567890`)) || !bytes.Contains(body, []byte(`"f": 1.50`)) || !bytes.Contains(body, []byte(`"<&>é"`)) || !bytes.HasSuffix(body, []byte("}\n")) {
		t.Fatalf("書き戻しで値が変わった: %s", body)
	}
}

func TestRefusalsAreSpokenInBothLanguagesAndKeepTheirKind(t *testing.T) {
	main := makeRepo(t)
	g := testGateway()
	broken := filepath.Join(main, "broken.json")
	if err := os.WriteFile(broken, []byte(`{"a": 1, "a": 2}`), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := g.ReadSettings(broken)
	if !errors.Is(err, errDuplicateKeys) {
		t.Errorf("同じ鍵の断りの種類が違う %v", err)
	}
	englishIs(t, message.FromError(err), broken+": The same key appears twice: a: The same key appears twice")
	gitIn(t, main, "add", "broken.json")
	err = g.KeepOutOfGit(main, "broken.json")
	if !errors.Is(err, errTracked) {
		t.Errorf("追跡済みの断りの種類が違う %v", err)
	}
	englishIs(t, message.FromError(err), "git is tracking broken.json (decide whether to remove it with git rm --cached, then run again): git is tracking it")
}

func englishIs(t *testing.T, text message.Text, want string) {
	t.Helper()
	if en := text.In(message.English); en != want {
		t.Errorf("%q（期待 %q）", en, want)
	}
}

func TestMainBranchRuleMatchesGit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git が無い")
	}
	dir := t.TempDir()
	same := func(fatalf func(string, ...any), name string) {
		cmd := exec.Command("git", "check-ref-format", "--branch", name)
		cmd.Dir, cmd.Env = dir, childEnv()
		gitOK := cmd.Run() == nil
		if oursOK := guardsettings.BranchProblem(name).In(message.Japanese) == ""; gitOK != oursOK {
			fatalf("git は通す=%v だが検めは通す=%v: %q", gitOK, oursOK, name)
		}
	}
	for _, name := range []string{"main]", "a..b", "main", "-x", "@", "a/.b", "x.lock", "a//b", "/a", "a/", "a.", "release/1.0", "a@{b", "a@b", "a]b", ".", ""} {
		same(t.Fatalf, name)
	}
	parts := []string{"main", "a", "b", "x", ".", "..", "/", "-", "]", "[", "@", "{", "}", "@{", ".lock", " ", "~", "^", ":", "?", "*", "\\", "\t", "\x7f", "é"}
	rapid.Check(t, func(t *rapid.T) {
		same(t.Fatalf, strings.Join(rapid.SliceOfN(rapid.SampledFrom(parts), 1, 5).Draw(t, "parts"), ""))
	})
}

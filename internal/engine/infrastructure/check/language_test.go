//declscope:core

package check

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

var japanese = regexp.MustCompile(`[\p{Hiragana}\p{Katakana}\p{Han}（）「」、。・]`)

func speaks(t *testing.T, err error, ja, en string) {
	t.Helper()
	if err == nil {
		t.Errorf("誤りが無い（期待 %q）", ja)
		return
	}
	got := message.FromError(err)
	if !strings.HasPrefix(got.In(message.Japanese), ja) || !strings.HasPrefix(got.In(message.English), en) || japanese.MatchString(got.In(message.English)) {
		t.Errorf("%q・%q（期待 %q・%q）", got.In(message.Japanese), got.In(message.English), ja, en)
	}
}

func TestCheckFailuresSpeakBothLanguages(t *testing.T) {
	ctx := context.Background()
	dir, now := t.TempDir(), (&tickClock{}).Now
	speaks(t, ErrNoWay, "検査の決め方が無い（対象のリポジトリに "+tableRel+" を置くか、設定の check-command を書く）",
		"There is no way to choose checks (put "+tableRel+" in the target repository, or set check-command)")

	_, _, err := NewChecks([]string{script(t, "exit 1")}, nil, nil, now, Commands{}).Plan(ctx, dir)
	speaks(t, err, "検査を選べない: ", "Cannot choose the checks: ")
	_, _, err = NewChecks(nil, []string{script(t, "exit 2")}, nil, now, Commands{}).Run(ctx, dir, "G1")
	speaks(t, err, "終了コード 2: ", "exit code 2: ")
	_, _, err = NewChecks(nil, []string{filepath.Join(dir, "none")}, nil, now, Commands{}).Run(ctx, dir, "G1")
	speaks(t, err, "検査を回せない: ", "Cannot run the checks: ")
	configured := NewChecks(nil, nil, nil, now, Commands{Check: "exit 3", Baseline: true, MainRef: "none", Project: dir})
	_, _, err = configured.Run(ctx, dir, CommandName)
	speaks(t, err, "check-command が落ちた（終了コード 3）: ", "check-command failed (exit code 3): ")
	if !errors.Is(err, wrap.CheckExitError(3)) {
		t.Errorf("終了コードを取り出せない: %v", err)
	}
	_, _, err = configured.Run(ctx, filepath.Join(dir, "none"), CommandName)
	speaks(t, err, "check-command を回せない: ", "Cannot run check-command: ")
	var exit wrap.CheckExitError
	if errors.As(err, &exit) {
		t.Errorf("起こせない検査に終了コード %d がある", exit)
	}
	_, _, err = configured.Run(ctx, dir, BaselineName)
	speaks(t, err, `none [] を展開できない: `, `Cannot unpack none []: `)

	project := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", project, "-c", "user.name=t", "-c", "user.email=t@e", "-c", "commit.gpgsign=false"}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	git("init", "-q", "-b", "main")
	if err := os.MkdirAll(filepath.Join(project, "tests"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, "tests", "g.sh"), []byte("# TestG\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	git("add", ".")
	git("commit", "-q", "-m", "one")

	unset := NewChecks(nil, nil, nil, now, Commands{Project: project})
	g := result.Guard{File: "tests/g.sh", Name: "TestG"}
	_, err = unset.Guard(ctx, "HEAD", "HEAD", g)
	speaks(t, err, "設定に harness.guard-test-command が無い", "harness.guard-test-command is not set in the settings")
	_, err = unset.Lint(ctx, "HEAD", "HEAD", result.Lint{})
	speaks(t, err, "設定に harness.guard-lint-command・harness.guard-lint-paths が無い",
		"harness.guard-lint-command and harness.guard-lint-paths is not set in the settings")

	guarded := NewChecks(nil, nil, nil, now, Commands{Guard: "exit 0", Project: project})
	_, err = guarded.Guard(ctx, "HEAD", "HEAD", result.Guard{File: "../x", Name: "TestG"})
	speaks(t, err, `ガードのファイル ["../x"] は場所 ["../x"] の下（リポジトリの中の相対の場所）、名は空でなくする`,
		`The guard files ["../x"] must be under ["../x"] (relative paths inside the repository) and the name must not be empty`)
	_, err = guarded.Guard(ctx, "HEAD", "HEAD", result.Guard{File: "tests/none.sh", Name: "TestG"})
	speaks(t, err, "ガードのファイルが直した後のコミットに無い: ", "The guard files are not in the commit after the fix: ")
	_, err = guarded.Guard(ctx, "HEAD", "HEAD", result.Guard{File: "tests/g.sh", Name: "TestMissing"})
	speaks(t, err, `ガードの名 TestMissing がファイル ["tests/g.sh"] に無い`, `The guard name TestMissing is not in the files ["tests/g.sh"]`)
	// WHY: NUL の入った環境変数は起こす前に断られるので、ガードを起こせない場面になる
	broken := NewChecks(nil, nil, []string{"A=\x00"}, now, Commands{Guard: "exit 0", Project: project})
	_, err = broken.Guard(ctx, "HEAD", "HEAD", g)
	speaks(t, err, "ガードを回せない: ", "Cannot run the guard: ")
	speaks(t, guardFailed(4, "", "R1", []string{"a.go"}), `規則 R1 の名と、直す前の中身に戻ったコードのファイル ["a.go"] を出さずに落ちた（終了コード 4）`,
		`It failed without naming the rule R1 and a code file ["a.go"] that was returned to its content before the fix (exit code 4)`)

	c := &checks{cmds: Commands{Project: project}}
	_, err = c.reverted(ctx, "none", "HEAD", []string{"tests"})
	speaks(t, err, "直しが変えたファイルを読めない: ", "Cannot read the files the fix changed: ")
	_, err = c.reverted(ctx, "HEAD", "HEAD", []string{"tests"})
	speaks(t, err, "直しが lint の場所の外で、直す前からあるファイルを変えていない（規則が直す前の中身で見つける物が無い）",
		"The fix changes no existing file outside the lint paths (the rule has nothing to find in the content before the fix)")
}

func TestAFailedCheckOfTheTableIsExplainedInTheLanguageOfTheLoop(t *testing.T) {
	run := script(t, `printf '=== GO1 ===\nboom\n\n失敗: GO1（終了コード 3）\n\n| 検査 | 結果 |\n'; exit 3`)
	_, _, err := NewChecks(nil, []string{run}, nil, (&tickClock{}).Now, Commands{}).Run(context.Background(), t.TempDir(), "GO1")
	speaks(t, err, "終了コード 3: GO1（終了コード 3）\n=== GO1 ===", "exit code 3: GO1 (exit code 3)\n=== GO1 ===\nboom")

	selector := script(t, `printf '| 検査 | 判定 | 理由 |\n|---|---|---|\n| T1 Go の試験 | 回す | G1 |\n\n=== T1 Go の試験 ===\n`+
		`T1: 前に通った控えが無い\n| T1 の単位 | 判定 | 理由 |\n|---|---|---|\n| 全体 | 流す | 初回 |\n\n--- FAIL: TestHeader\n\n失敗: T1（終了コード 1）\n'; exit 1`)
	_, _, err = NewChecks(nil, []string{selector}, nil, (&tickClock{}).Now, Commands{}).Run(context.Background(), t.TempDir(), "T1")
	speaks(t, err, "終了コード 1: T1（終了コード 1）\n", "exit code 1: T1 (exit code 1)\n=== T1 ===\n--- FAIL: TestHeader")
}

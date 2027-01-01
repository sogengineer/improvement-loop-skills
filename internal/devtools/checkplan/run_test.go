//declscope:core

package checkplan

import (
	"path/filepath"
	"strings"
	"testing"
)

func runMini(t *testing.T, tl *tool, files []string, noSkip bool) int {
	t.Helper()
	p, err := selectPlan(miniTable(), selectInput{files: files, base: "main", mergeBase: "0123456789abcdef", occasion: occasionPR})
	if err != nil {
		t.Fatal(err)
	}
	return tl.run(p, miniTable(), "", noSkip)
}

func TestRunRunsTheChosenChecksInTheTableOrder(t *testing.T) {
	tl, runner, out := testTool(t, newFakeWorktree())
	if code := runMini(t, tl, []string{"docs/a.md"}, false); code != 0 {
		t.Fatalf("%d\n%s", code, out.String())
	}
	if got := strings.Join(runner.ran, "|"); got != "run x" {
		t.Fatalf("%s", got)
	}
	if !strings.Contains(out.String(), "選んだ検査はすべて通った") || len(runLines(t, tl)) != 1 {
		t.Fatalf("要約と回した記録が出ていない\n%s", out.String())
	}
}

func chain(checks ...check) (plan, table) {
	p := plan{mergeBase: "0123456789abcdef", occasion: occasionPR}
	for _, c := range checks {
		p.order = append(p.order, c.ID)
	}
	return p, table{checks: checks}
}

func TestRunRunsTheRestAfterAFailureAndListsEveryFailedCheck(t *testing.T) {
	tl, runner, out := testTool(t, newFakeWorktree())
	p, tb := chain(
		check{ID: "A", Commands: []command{{Cwd: ".", Argv: []string{"a1"}}, {Cwd: ".", Argv: []string{"a2"}}}},
		check{ID: "B", Commands: cmds("b")},
		check{ID: "C", Commands: cmds("c")},
	)
	runner.codes["a1"], runner.codes["a2"], runner.codes["c"] = 3, 4, 5
	runner.prints["a1"] = "first.go:1: 一つ目の違反\n"
	runner.printsErrors["a2"] = "second.go:2: 二つ目の違反\n"
	runner.prints["c"] = "## 落ちた検査\n失敗: ZZ（終了コード 9）\n\x1b[31mthird.go:3: 色付き\x1b[0m\n"
	if code := tl.run(p, tb, "", false); code != 3 {
		t.Fatalf("%d", code)
	}
	if got := strings.Join(runner.ran, "|"); got != "a1|a2|b|c" {
		t.Fatalf("落ちても残りを流す: %s", got)
	}
	want := `
## 落ちた検査

失敗: A（終了コード 3）
  $ (.) a1
  first.go:1: 一つ目の違反
  $ (.) a2
  second.go:2: 二つ目の違反
失敗: C（終了コード 5）
  $ (.) c
  ## 落ちた検査
  失敗: ZZ（終了コード 9）
  third.go:3: 色付き
`
	if list := out.String()[strings.LastIndex(out.String(), "\n## 落ちた検査\n"):]; list != want {
		t.Fatalf("末尾の一覧:\n%s", list)
	}
	if line := runLines(t, tl)[0]; !strings.Contains(line, `"exit_code":3`) || !strings.Contains(line, `"ran":["A","B","C"]`) {
		t.Fatalf("%s", line)
	}
	if countFiles(t, filepath.Join(tl.dir, "passed")) != 1 {
		t.Fatalf("通った B だけを控える")
	}
}

func TestRunExitsNonZeroWhereverTheFailureIs(t *testing.T) {
	for _, broken := range []string{"a", "b", "c"} {
		tl, runner, _ := testTool(t, newFakeWorktree())
		p, tb := chain(check{ID: "A", Commands: cmds("a")}, check{ID: "B", Commands: cmds("b")}, check{ID: "C", Commands: cmds("c")})
		runner.codes[broken] = 7
		if code := tl.run(p, tb, "", false); code != 7 || len(runner.ran) != 3 {
			t.Fatalf("%s が落ちる: %d %v", broken, code, runner.ran)
		}
	}
}

func TestRunHoldsTheChecksWhoseInputsAreMissingAndNeverCountsThemAsPassed(t *testing.T) {
	const install = "corepack pnpm install --frozen-lockfile --offline"
	cases := []struct {
		broken         []string
		ran, notReach  string
		passedInRecord int
	}{
		{nil, "static|build|e2e|unit", `"not_reached":[]`, 4},
		{[]string{"static"}, "static|" + install + "|build|e2e|unit", `"not_reached":[]`, 3},
		{[]string{"static", install}, "static|" + install, `"not_reached":["B","E","V"]`, 0},
		{[]string{"build"}, "static|build|unit", `"not_reached":["E"]`, 2},
		{[]string{"static", "build"}, "static|" + install + "|build|unit", `"not_reached":["E"]`, 1},
	}
	for _, c := range cases {
		tl, runner, out := testTool(t, newFakeWorktree())
		p, tb := chain(
			check{ID: "S", InstallsDeps: true, Commands: []command{{Cwd: "board", Argv: []string{"static"}}}},
			check{ID: "B", UsesDeps: true, Commands: cmds("build")},
			check{ID: "E", UsesDeps: true, Requires: "B", Commands: cmds("e2e")},
			check{ID: "V", UsesDeps: true, Commands: cmds("unit")},
		)
		for _, argv := range c.broken {
			runner.codes[argv] = 1
		}
		code := tl.run(p, tb, "", false)
		if got := strings.Join(runner.ran, "|"); got != c.ran || (code == 0) != (c.broken == nil) {
			t.Fatalf("%v: %d %s", c.broken, code, got)
		}
		if line := runLines(t, tl)[0]; !strings.Contains(line, c.notReach) {
			t.Fatalf("%v: %s", c.broken, line)
		}
		if strings.Contains(c.notReach, `"E"`) && !strings.Contains(out.String(), "\n流していない: E（") {
			t.Fatalf("%v: 訳が出ていない\n%s", c.broken, out.String())
		}
		if passed := countFiles(t, filepath.Join(tl.dir, "passed")); passed != c.passedInRecord {
			t.Fatalf("%v: 控えは通った検査だけ: %d", c.broken, passed)
		}
	}
}

func TestRunReusesAPassedCheckOnTheSameTreeAndRunsAgainWhenTheTreeChanges(t *testing.T) {
	wt := newFakeWorktree()
	tl, runner, _ := testTool(t, wt)
	files := []string{"docs/a.md"}
	if runMini(t, tl, files, false) != 0 {
		t.Fatal("1回目")
	}
	runner.ran = nil
	if runMini(t, tl, files, false) != 0 || len(runner.ran) != 0 {
		t.Fatalf("同じ木では前の結果を使い、流さない: %v", runner.ran)
	}
	if line := runLines(t, tl)[1]; !strings.Contains(line, `"reused":["X"]`) {
		t.Fatalf("2回目は reused: %s", line)
	}
	wt.tree.work = "w2"
	if runMini(t, tl, files, false) != 0 || len(runner.ran) != 1 {
		t.Fatalf("木が変われば流す: %v", runner.ran)
	}
	runner.ran = nil
	if runMini(t, tl, files, true) != 0 || len(runner.ran) != 1 {
		t.Fatalf("--no-skip は使い回さない")
	}
}

func TestRunNeverReusesWhenTheTreeCannotBeKnown(t *testing.T) {
	wt := newFakeWorktree()
	wt.tree, wt.treeProblem = trees{}, "HEAD の木のハッシュを取れない"
	tl, runner, _ := testTool(t, wt)
	for i := 0; i < 2; i++ {
		runner.ran = nil
		if runMini(t, tl, []string{"docs/a.md"}, false) != 0 || len(runner.ran) != 1 {
			t.Fatalf("木を取れないときは毎回流す（%d 回目）", i+1)
		}
	}
	if countFiles(t, filepath.Join(tl.dir, "passed")) != 0 {
		t.Fatalf("指紋を取れないときは控えない")
	}
}

func TestRunRecordsTheChromeVersionOnlyWhenAllChromeChecksPassed(t *testing.T) {
	tl, _, _ := testTool(t, newFakeWorktree())
	p, err := selectPlan(miniTable(), selectInput{files: []string{"docs/a.md"}, mergeBase: "0123456789abcdef", chrome: "版が変わった", occasion: occasionPR})
	if err != nil {
		t.Fatal(err)
	}
	if code := tl.run(p, miniTable(), "Chrome 1", false); code != 0 {
		t.Fatalf("%d", code)
	}
	if got, ok := recordedChrome(); !ok || got != "Chrome 1" {
		t.Fatalf("Chrome を使う検査が通ったので版を控える: %q", got)
	}
}

func TestChromeReason(t *testing.T) {
	cases := []struct {
		current     string
		hasCurrent  bool
		recorded    string
		hasRecorded bool
		want        string
	}{
		{"", false, "", false, "Chrome の版を読めない"},
		{"c", true, "", false, "前回 Chrome を使う検査を通したときの Chrome の版の控えが無い（今は c）"},
		{"c2", true, "c1", true, "Chrome の版が変わった（c1 から c2）"},
		{"c", true, "c", true, ""},
	}
	for _, c := range cases {
		if got := chromeReason(c.current, c.hasCurrent, c.recorded, c.hasRecorded); got != c.want {
			t.Fatalf("%q（期待 %q）", got, c.want)
		}
	}
}

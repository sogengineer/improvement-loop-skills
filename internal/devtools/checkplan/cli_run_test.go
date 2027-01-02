//declscope:core

package checkplan

import (
	"strings"
	"testing"
)

const tinyTable = `{"version": 1, "base_default": "main",
 "groups": [{"id": "S", "label": "ソース", "globs": ["src/**"]}],
 "checks": [{"id": "A", "label": "検査A", "commands": [{"cwd": ".", "argv": ["sh", "-c", "echo ran-a >> ../ran.log; exit 0"]}]},
            {"id": "B", "label": "検査B", "commands": [{"cwd": ".", "argv": ["sh", "-c", "echo base={base}; exit 7"]}]}],
 "table": {"UNMATCHED": "all", "S": ["A", "B"]}, "triggers": {}}`

func TestRunReusesAPassedCheckAndListsAFailure(t *testing.T) {
	w := newWorld(t, tinyTable)
	writeFile(t, w.repo, "src/a.ts", "changed\n")
	first := w.runGo(t, "run", "--base", "main")
	for _, part := range []string{"=== A 検査A ===", "A: 前に通った控えが無い", "=== B 検査B ===", "base=main", "## 落ちた検査\n\n失敗: B（終了コード 7）\n  $ (.) sh -c echo base=main; exit 7\n  base=main", "[exit 7]"} {
		if !strings.Contains(first, part) {
			t.Fatalf("%q が無い\n%s", part, first)
		}
	}
	second := w.runGo(t, "run", "--base", "main")
	if !strings.Contains(second, "前の結果を使った") || strings.Count(second, "echo ran-a") > 1 {
		t.Fatalf("2回目は A を使い回す\n%s", second)
	}
	skipless := w.runGo(t, "run", "--base", "main", "--no-skip")
	if !strings.Contains(skipless, "A: --no-skip が指定された") {
		t.Fatalf("--no-skip は使い回さない\n%s", skipless)
	}
	times := w.runGo(t, "times")
	if !strings.Contains(times, "記録 3 回") || !strings.Contains(times, "| A | 速い | 2 |") {
		t.Fatalf("回した記録から時間を出せる\n%s", times)
	}
}

func TestInputsAndLintReportTheUnitsOfTheHeavyChecks(t *testing.T) {
	w := newWorld(t, tinyTable)
	inputs := w.runGo(t, "inputs")
	if !strings.Contains(inputs, "## T1（単位 1）") || !strings.Contains(inputs, "- Runner: 入力") || !strings.Contains(inputs, "## M1（単位 0）") {
		t.Fatalf("%s", inputs)
	}
	if lint := w.runGo(t, "lint"); !strings.Contains(lint, "入力 ") || !strings.Contains(lint, "[exit 1]") {
		t.Fatalf("T1・M1 の入力が表に選ばれていなければ落とす: %s", lint)
	}
}

func TestUnknownSubcommandAndBrokenFlagsAreUsageErrors(t *testing.T) {
	w := newWorld(t, tinyTable)
	if got := w.runGo(t, "nonsense"); !strings.Contains(got, "知らないサブコマンド") || !strings.Contains(got, "[exit 2]") {
		t.Fatal(got)
	}
	if got := w.runGo(t, "plan", "--stage", "bogus"); !strings.Contains(got, "[exit 2]") {
		t.Fatal(got)
	}
	if got := w.runGo(t, "quarantine"); !strings.Contains(got, "[exit 2]") {
		t.Fatal(got)
	}
}

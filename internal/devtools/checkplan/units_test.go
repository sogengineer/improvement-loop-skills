//declscope:core

package checkplan

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestStripSpecCommentsKeepsCodeAndDropsBothCommentKinds(t *testing.T) {
	text := "EXTENDS A \\* EXTENDS Hidden\nB (* nested (* inner *) EXTENDS Gone *) C\n"
	if got := stripSpecComments(text); got != "EXTENDS A \nB  C\n" {
		t.Fatalf("%q", got)
	}
}

func specWorld() *fakeWorktree {
	wt := newFakeWorktree()
	wt.files = []string{"spec/Main.tla", "spec/Main.cfg", "spec/Helper.tla", "spec/Other.tla"}
	wt.specs = []string{"spec/Main.tla", "spec/Other.tla"}
	wt.working["spec/Main.tla"] = "---- MODULE Main ----\nEXTENDS Naturals, Helper\n(* EXTENDS Hidden *)\n"
	wt.working["spec/Main.cfg"] = "CONSTANTS Foo <- [Helper]\n"
	wt.working["spec/Helper.tla"] = "---- MODULE Helper ----\nINSTANCE Missing\n"
	wt.working["spec/Other.tla"] = "---- MODULE Other ----\nEXTENDS Sequences\n"
	return wt
}

func TestSpecInputsFollowExtendsInstanceAndTheConfigurationTransitively(t *testing.T) {
	wt := specWorld()
	files, unknown := SpecInputs(wt.ReadWorking, "spec/Main.tla", wt.files)
	if want := []string{"spec/Helper.tla", "spec/Main.cfg", "spec/Main.tla"}; !slices.Equal(files, want) {
		t.Fatalf("%v", files)
	}
	if len(unknown) != 1 || !strings.Contains(unknown[0], "モジュール Missing を見つけられない") {
		t.Fatalf("見つけられない参照は分からない所に残す: %v", unknown)
	}
}

func TestUnitsDeriveOneUnitPerSpecAndLedgersAreAlwaysUnknown(t *testing.T) {
	wt := specWorld()
	tl, _, _ := testTool(t, wt)
	units, problems := tl.units("T1", wt.files)
	if len(problems) != 0 || len(units) != 2 || units[0].label != "Main" || units[1].label != "Other" {
		t.Fatalf("%v %+v", problems, units)
	}
	ledgers := []string{"tools/property-ledger/a.json", "tools/property-ledger/retired.json", "tools/property-ledger/mutants/a.json"}
	units, _ = tl.units("M1", ledgers)
	if len(units) != 1 || units[0].name != "a.json" || len(units[0].in.unknown) == 0 {
		t.Fatalf("台帳の単位は入力を導けない印つきで、毎回流す: %+v", units)
	}
}

func TestRunUnitsSkipsAnUnchangedSpecAndRunsOnlyTheChangedOne(t *testing.T) {
	wt := specWorld()
	wt.working["spec/Helper.tla"] = "---- MODULE Helper ----\n"
	tl, _, out := testTool(t, wt)
	var calls [][]string
	run := func(extra []string) int {
		calls = append(calls, extra)
		return 0
	}
	if code, _, _ := tl.runUnits(t1Check(), run, false); code != 0 || len(calls) != 1 || calls[0] != nil {
		t.Fatalf("初めは全部流す: %v", calls)
	}
	wt.working["spec/Other.tla"] += "\n"
	calls = nil
	code, note, _ := tl.runUnits(t1Check(), run, false)
	if code != 0 || len(calls) != 1 || !slices.Equal(calls[0], []string{"--spec", "spec/Other.tla"}) || !strings.Contains(note, "一部を省いた（流した 1・省いた 1）") {
		t.Fatalf("変わった仕様だけ流す: %v %s\n%s", calls, note, out.String())
	}
	calls = nil
	if code, note, _ = tl.runUnits(t1Check(), run, false); code != 0 || len(calls) != 0 || !strings.HasPrefix(note, "省いた（2 単位すべて") {
		t.Fatalf("全部同じなら流さない: %v %s", calls, note)
	}
}

func TestStoreRecordsLooksUpAndForgetsOldEntries(t *testing.T) {
	wt := newFakeWorktree()
	tl, _, _ := testTool(t, wt)
	u := unit{check: "X", name: treeUnitName, label: "X", in: newInputs()}
	first := tl.decide(u, false, nil)
	if first.skip || first.reason != "前に通った控えが無い" {
		t.Fatalf("%+v", first)
	}
	if err := tl.record(first, "h", "when"); err != nil {
		t.Fatal(err)
	}
	if again := tl.decide(u, false, nil); !again.skip || again.reason != "前に通った版と入力が同じなので省いた（h・when）" {
		t.Fatalf("%+v", again)
	}
	wt.working["go.mod"] = "module y"
	if moved := tl.decide(u, false, nil); moved.skip || moved.reason != "入力が変わった（tools）" {
		t.Fatalf("%+v", moved)
	}
	if err := os.WriteFile(tl.passedPath(first.digest), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	wt.working["go.mod"] = "module x"
	if broken := tl.decide(u, false, nil); broken.skip || !strings.HasPrefix(broken.reason, "控えが壊れているので流す") {
		t.Fatalf("%+v", broken)
	}
	stale := tl.now().Add(-30 * 24 * time.Hour)
	if err := os.Chtimes(tl.passedPath(first.digest), stale, stale); err != nil {
		t.Fatal(err)
	}
	tl.prune()
	if _, err := os.Stat(tl.passedPath(first.digest)); !os.IsNotExist(err) {
		t.Fatal("14 日を過ぎた控えは消す")
	}
	if n := countFiles(t, filepath.Join(tl.dir, "passed")); n != 0 {
		t.Fatalf("半端な一時ファイルを残さない: %d", n)
	}
}

func TestRunLogAppendsAndKeepsOnlyTheNewestLines(t *testing.T) {
	tl, _, _ := testTool(t, newFakeWorktree())
	if _, err := readLines(filepath.Join(tl.dir, "runs.jsonl")); !os.IsNotExist(err) {
		t.Fatalf("まだ無い記録: %v", err)
	}
	for i := 0; i < 5003; i++ {
		if err := tl.appendRun([]byte(fmt.Sprintf(`{"n":%d}`, i))); err != nil {
			t.Fatal(err)
		}
	}
	lines := runLines(t, tl)
	if len(lines) != 5000 || lines[0] != `{"n":3}` || lines[4999] != `{"n":5002}` {
		t.Fatalf("%d", len(lines))
	}
	if n := countFiles(t, tl.dir); n != 2 {
		t.Fatalf("記録とロックだけが残る: %d", n)
	}
}

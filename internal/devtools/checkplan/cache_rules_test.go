//declscope:core

package checkplan

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"
)

func smallText() *rapid.Generator[string] { return rapid.StringMatching(`[a-z]{1,8}`) }

func cachedUnit(file string, extra map[string]any) unit {
	in := newInputs()
	in.files[file] = true
	return unit{check: "X", name: "n", label: "n", in: in, extra: extra}
}

func TestDecideRunsAgainWhenAnyOneInputChangesAndSkipsWhenNothingChanged(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		wt := newFakeWorktree()
		wt.working["a.txt"] = "a"
		tl, _, _ := testTool(t, wt)
		u, argv := cachedUnit("a.txt", map[string]any{"k": "v"}), cmds("run", "x")
		first := tl.decide(u, false, argv)
		if first.skip {
			r.Fatalf("控えが無いのに省いた: %s", first.reason)
		}
		if err := tl.record(first, "h", "t"); err != nil {
			r.Fatal(err)
		}
		suffix := smallText().Draw(r, "suffix")
		change := rapid.SampledFrom([]string{"file", "tool", "toolchain", "extra", "commands", "none", "garbled", "mismatched"}).Draw(r, "change")
		switch change {
		case "file":
			wt.working["a.txt"] += suffix
		case "tool":
			wt.working["go.mod"] += suffix
		case "toolchain":
			tl.toolchain = func() []any { return []any{[]any{"go", "go-" + suffix}} }
		case "extra":
			u.extra = map[string]any{"k": "v" + suffix}
		case "commands":
			argv = cmds("run", "x", suffix)
		case "garbled":
			writeText(r, tl.passedPath(first.digest), "{")
		case "mismatched":
			writeText(r, tl.passedPath(first.digest), string(canonicalJSON(map[string]any{"check": "X", "unit": "n", "digest": "other", "head": "h", "time": "t", "manifest": first.manifest})))
		}
		again := tl.decide(u, false, argv)
		if want := change == "none"; again.skip != want {
			r.Fatalf("%s: 省く=%v のはず（%s）", change, want, again.reason)
		}
	})
}

func writeText(r interface{ Fatal(args ...any) }, path, text string) {
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		r.Fatal(err)
	}
}

func TestPassedUnitsAreKeptButFailedOrMovedUnitsAreNeverKept(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		mode := rapid.SampledFrom([]string{"pass", "fail", "move"}).Draw(r, "mode")
		perTree := rapid.Bool().Draw(r, "perTree")
		wt := newFakeWorktree()
		wt.specs, wt.files, wt.working["s/A.tla"] = []string{"s/A.tla"}, []string{"s/A.tla"}, "a"
		tl, _, _ := testTool(t, wt)
		calls := 0
		step := func() int {
			calls++
			switch mode {
			case "fail":
				return 1
			case "move":
				wt.tree.work, wt.working["s/A.tla"] = "moved", "b"
			}
			return 0
		}
		once := func() {
			if perTree {
				p, err := selectPlan(miniTable(), selectInput{files: []string{"docs/a.md"}, mergeBase: "0123456789abcdef", occasion: occasionPR})
				if err != nil {
					r.Fatal(err)
				}
				tl.runCommand = func(command, bool) int { return step() }
				tl.run(p, miniTable(), "", false)
				return
			}
			tl.runUnits(t1Check(), func([]string) int { return step() }, false)
		}
		once()
		kept := countFiles(t, filepath.Join(tl.dir, "passed"))
		if want := map[bool]int{true: 1, false: 0}[mode == "pass"]; kept != want {
			r.Fatalf("%s・木=%v: 控えが %d 件（%d 件のはず）", mode, perTree, kept, want)
		}
		wt.tree.work, wt.working["s/A.tla"] = "w1", "a"
		before := calls
		once()
		if reran := calls > before; reran == (mode == "pass") {
			r.Fatalf("%s・木=%v: 元に戻した後に流し直す=%v", mode, perTree, reran)
		}
	})
}

func TestTreeUnitRunsAgainWhenAnyOneOfItsInputsChanges(t *testing.T) {
	c := check{ID: "C", UsesChrome: true, Commands: cmds("run", "c")}
	rapid.Check(t, func(r *rapid.T) {
		tl, _, _ := testTool(t, newFakeWorktree())
		tr, argv, chrome, mergeBase := trees{work: "w", index: "i", head: "h"}, c.Commands, "Chrome 1", "mb"
		t.Setenv("LOOP_RULE_PROBE", "1")
		decide := func() decision { return tl.decide(tl.treeUnit(c, tr, "", mergeBase, chrome), false, argv) }
		first := decide()
		if first.skip {
			r.Fatal("控えが無いのに省いた")
		}
		if err := tl.record(first, "h", "t"); err != nil {
			r.Fatal(err)
		}
		suffix := smallText().Draw(r, "suffix")
		change := rapid.SampledFrom([]string{"work", "index", "head", "mergeBase", "env", "toolchain", "chrome", "commands", "none"}).Draw(r, "change")
		switch change {
		case "work":
			tr.work += suffix
		case "index":
			tr.index += suffix
		case "head":
			tr.head += suffix
		case "mergeBase":
			mergeBase += suffix
		case "env":
			t.Setenv("LOOP_RULE_PROBE", suffix)
		case "toolchain":
			tl.toolchain = func() []any { return []any{[]any{"go", suffix}} }
		case "chrome":
			chrome += suffix
		case "commands":
			argv = cmds("run", "c", suffix)
		}
		if again := decide(); again.skip != (change == "none") {
			r.Fatalf("%s: 省く=%v（%s）", change, again.skip, again.reason)
		}
	})
}

func TestUsedCachesSurviveThePruneWhileUnusedOldOnesAreRemoved(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		wt := newFakeWorktree()
		wt.working["a.txt"] = "a"
		tl, _, _ := testTool(t, wt)
		count := rapid.IntRange(1, 4).Draw(r, "count")
		type kept struct {
			digest string
			old    bool
			used   bool
		}
		var all []kept
		for i := 0; i < count; i++ {
			u := cachedUnit("a.txt", map[string]any{"i": i})
			u.name = fmt.Sprintf("n%d", i)
			d := tl.decide(u, false, nil)
			if err := tl.record(d, "h", "t"); err != nil {
				r.Fatal(err)
			}
			days := rapid.IntRange(0, 30).Filter(func(n int) bool { return n != keepDays }).Draw(r, "days")
			when := tl.now().Add(-time.Duration(days) * hoursPerDay * time.Hour)
			for _, path := range []string{tl.passedPath(d.digest), tl.latestPath(unitKey(d.unit.check, d.unit.name))} {
				if err := os.Chtimes(path, when, when); err != nil {
					r.Fatal(err)
				}
			}
			used := rapid.Bool().Draw(r, "used")
			if used && !tl.decide(u, false, nil).skip {
				r.Fatal("控えがあるのに省かなかった")
			}
			all = append(all, kept{digest: d.digest, old: days > keepDays, used: used})
		}
		fresh := cachedUnit("a.txt", map[string]any{"fresh": true})
		fresh.name = "fresh"
		if err := tl.record(tl.decide(fresh, false, nil), "h", "t"); err != nil {
			r.Fatal(err)
		}
		for _, k := range all {
			_, err := os.Stat(tl.passedPath(k.digest))
			if gone := err != nil; gone != (k.old && !k.used) {
				r.Fatalf("控え（古い=%v・使った=%v）が消えた=%v", k.old, k.used, gone)
			}
		}
	})
}

func TestRunsLogKeepsOnlyTheNewestLines(t *testing.T) {
	tl, _, _ := testTool(t, newFakeWorktree())
	var seeded []string
	for i := 0; i < keepRuns; i++ {
		seeded = append(seeded, fmt.Sprintf(`{"n":%d}`, i))
	}
	writeText(t, filepath.Join(tl.dir, "runs.jsonl"), strings.Join(seeded, "\n")+"\n")
	for i := 0; i < 3; i++ {
		if err := tl.appendRun([]byte(fmt.Sprintf(`{"n":%d}`, keepRuns+i))); err != nil {
			t.Fatal(err)
		}
	}
	lines := runLines(t, tl)
	if len(lines) != keepRuns || lines[0] != `{"n":3}` || lines[len(lines)-1] != fmt.Sprintf(`{"n":%d}`, keepRuns+2) {
		t.Fatalf("最新 %d 行だけ残る: %d 行・先頭 %s・末尾 %s", keepRuns, len(lines), lines[0], lines[len(lines)-1])
	}
}

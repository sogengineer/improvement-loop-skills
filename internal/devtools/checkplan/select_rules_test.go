//declscope:core

package checkplan

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"pgregory.net/rapid"
)

func TestForcedAllOnlyForAnEmptyDiffAnAllGroupOrAChangeOfTheTableShape(t *testing.T) {
	shapes := map[string]table{
		"none": miniTable(), "label": miniTableWith(miniChange{xCanon: "check-x2"}), "row": miniTableWith(miniChange{srcRow: []entry{{Check: "Q"}}, srcCanon: "r2"}),
		"version": miniTableWith(miniChange{version: "2"}), "all-group": miniTableWith(miniChange{depAsRows: true}),
	}
	rapid.Check(t, func(r *rapid.T) {
		files := rapid.SliceOfNDistinct(fileNames(), 0, 6, func(s string) string { return s }).Draw(r, "files")
		shape := rapid.SampledFrom([]string{"none", "label", "row", "version", "all-group"}).Draw(r, "shape")
		now := shapes[shape]
		change := tableChanges(miniTable(), baseReadable, now, files, files)
		p, err := selectPlan(now, selectInput{files: files, occasion: occasionPR, change: change})
		if err != nil {
			r.Fatal(err)
		}
		want := len(files) == 0 || shape == "version" || shape == "all-group"
		for _, f := range files {
			if rw, _ := find(now.rows, now.groupOf(f, nil)); rw.all {
				want = true
			}
		}
		if (p.forcedAll != "") != want {
			r.Fatalf("すべて回す=%q（回すのは %v のはず・形の変化 %s・差分 %v）", p.forcedAll, want, shape, files)
		}
	})
}

func randomChecks(r *rapid.T) []check {
	count := rapid.IntRange(2, 6).Draw(r, "checks")
	checks := make([]check, count)
	for i := range checks {
		checks[i] = check{ID: fmt.Sprintf("k%d", i), Label: "l", Commands: cmds("run", fmt.Sprint(i)),
			UsesDeps: rapid.Bool().Draw(r, "usesDeps"), InstallsDeps: rapid.Bool().Draw(r, "installsDeps")}
		if need := rapid.IntRange(-1, count-1).Draw(r, "requires"); need >= 0 && need != i {
			checks[i].Requires = fmt.Sprintf("k%d", need)
		}
	}
	return checks
}

func TestTreeDecisionsRunWhatARunningCheckNeedsBuiltOrInstalled(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		checks := randomChecks(r)
		tl, _, _ := testTool(t, newFakeWorktree())
		tr := trees{work: "w", index: "i", head: "h"}
		p, byID, redo := plan{mergeBase: "mb"}, map[string]check{}, map[string]bool{}
		for _, c := range checks {
			p.order = append(p.order, c.ID)
			byID[c.ID] = c
			if err := tl.record(tl.decide(tl.treeUnit(c, tr, "", p.mergeBase, ""), false, c.Commands), "h", "t"); err != nil {
				r.Fatal(err)
			}
			if rapid.Bool().Draw(r, "changed") {
				redo[c.ID] = true
				moved := c
				moved.Commands = cmds("moved", c.ID)
				byID[c.ID] = moved
			}
		}
		for grown := true; grown; {
			grown = false
			for _, c := range checks {
				for _, need := range []string{c.Requires} {
					if redo[c.ID] && need != "" && !redo[need] {
						redo[need], grown = true, true
					}
				}
				for _, i := range checks {
					if redo[c.ID] && c.UsesDeps && i.InstallsDeps && !redo[i.ID] {
						redo[i.ID], grown = true, true
					}
				}
			}
		}
		got := tl.decideTrees(p, byID, false, "", tr, "")
		for _, c := range checks {
			if got[c.ID].skip == redo[c.ID] {
				r.Fatalf("%s: 省く=%v（流すはず=%v・理由 %s）", c.ID, got[c.ID].skip, redo[c.ID], got[c.ID].reason)
			}
		}
	})
}

func TestSelectedChecksAreClosedUnderRequiresAndTheInstallerOfUsedDependencies(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		checks := randomChecks(r)
		var entries []entry
		for _, c := range checks {
			if rapid.Bool().Draw(r, "listed") {
				entries = append(entries, entry{Check: c.ID})
			}
		}
		tb := table{groups: []group{{ID: "G", Label: "g", globs: newGlobs([]string{"g/**"}), canon: "g"}}, checks: checks,
			rows: []row{{group: "G", entries: entries, canon: "r"}}}
		p, err := selectPlan(tb, selectInput{files: []string{"g/a"}, occasion: occasionPR})
		if err != nil {
			r.Fatal(err)
		}
		for _, c := range checks {
			if !slices.Contains(p.order, c.ID) {
				continue
			}
			if c.Requires != "" && !slices.Contains(p.order, c.Requires) {
				r.Fatalf("%s の前提 %s が選ばれていない: %v", c.ID, c.Requires, p.order)
			}
			for _, i := range checks {
				if c.UsesDeps && i.InstallsDeps && !slices.Contains(p.order, i.ID) {
					r.Fatalf("%s が使う依存を入れ直す %s が選ばれていない: %v", c.ID, i.ID, p.order)
				}
			}
		}
	})
}

func TestLintNamesExactlyTheInputsThatDoNotSelectTheHeavyCheck(t *testing.T) {
	patterns := []string{"a/**", "b/**", "tools/**"}
	rapid.Check(t, func(r *rapid.T) {
		tb := table{checks: []check{{ID: "T1"}, {ID: "M1"}}}
		for _, p := range patterns {
			id := strings.ToUpper(p[:1])
			tb.groups = append(tb.groups, group{ID: id, Label: id, Patterns: []string{p}, globs: newGlobs([]string{p}), canon: id})
			rw := row{group: id, all: rapid.Bool().Draw(r, "all"), canon: id}
			for _, c := range []string{"T1", "M1"} {
				if rapid.Bool().Draw(r, "entry") {
					rw.entries = append(rw.entries, entry{Check: c})
				}
			}
			tb.rows = append(tb.rows, rw)
		}
		for _, c := range []string{"T1", "M1"} {
			if only := rapid.SampledFrom(append([]string{""}, patterns...)).Draw(r, "trigger"); only != "" {
				tb.triggers = append(tb.triggers, trigger{check: c, patterns: []string{only}, globs: newGlobs([]string{only}), canon: c})
			}
		}
		wt := newFakeWorktree()
		wt.specs = []string{"a/S.tla"}
		wt.working["a/S.tla"] = "---- MODULE S ----\n===="
		tl, _, _ := testTool(t, wt)
		tl.sources = func(...string) ([]string, error) { return []string{"b/tool.go"}, nil }
		listed := []string{"a/S.tla", "tools/property-ledger/x.json", "tools/property-ledger/mutants/m.json"}
		inputs := map[string][]string{"T1": {"a/S.tla", "b/tool.go"}, "M1": {"b/tool.go", "tools/property-ledger/mutants/m.json", "tools/property-ledger/x.json"}}
		var want []string
		for _, c := range []string{"T1", "M1"} {
			for _, f := range inputs[c] {
				if !oracleSelects(tb, c, f) {
					want = append(want, fmt.Sprintf("%s: 入力 %s が変わっても %s が選ばれない", c, f, c))
				}
			}
		}
		got := tl.lintInputs(tb, listed)
		if len(got) != len(want) {
			r.Fatalf("名指しの数が違う: %v（期待 %v）", got, want)
		}
		for _, w := range want {
			if !slices.ContainsFunc(got, func(g string) bool { return strings.HasPrefix(g, w) }) {
				r.Fatalf("%q を名指ししていない: %v", w, got)
			}
		}
	})
}

func oracleSelects(tb table, checkID, file string) bool {
	rw, _ := find(tb.rows, tb.groupOf(file, nil))
	if rw.all || slices.ContainsFunc(rw.entries, func(e entry) bool { return e.Check == checkID }) {
		return true
	}
	return slices.ContainsFunc(tb.triggers, func(tr trigger) bool { return tr.check == checkID && tr.globs.match(file) })
}

func realTable(t testing.TB) table {
	t.Helper()
	raw, err := os.ReadFile("../../../tools/check-plan.json")
	if err != nil {
		t.Fatal(err)
	}
	tb, err := decodeTable(raw)
	if err != nil {
		t.Fatal(err)
	}
	return tb
}

func samplePath(pattern string) string {
	return strings.NewReplacer("**/", "d/", "**", "d/x", "*", "x").Replace(pattern)
}

func realPaths(tb table) []string {
	paths := make([]string, 0, len(tb.groups)+1)
	paths = append(paths, "stray/q.bin")
	for _, g := range tb.groups {
		for _, p := range g.Patterns {
			paths = append(paths, samplePath(p))
		}
	}
	for _, rw := range tb.rows {
		for _, e := range rw.entries {
			for _, p := range e.IfAny {
				paths = append(paths, samplePath(p))
			}
		}
	}
	return paths
}

func TestRealTableNamesTheFilesWithoutARowExactlyAndSelectsTheImpactCheckForAnyDiff(t *testing.T) {
	tb := realTable(t)
	if !slices.Contains(tb.noRows, "BALL") {
		t.Fatalf("受け皿の組 BALL が行の無い組に入っていない: %v", tb.noRows)
	}
	pool := realPaths(tb)
	rapid.Check(t, func(r *rapid.T) {
		files := rapid.SliceOfNDistinct(rapid.SampledFrom(pool), 1, 6, func(s string) string { return s }).Draw(r, "files")
		deleted := map[string]bool{}
		wt := newFakeWorktree()
		for _, f := range files {
			if rapid.Bool().Draw(r, "deleted "+f) {
				deleted[f], wt.deleted = true, append(wt.deleted, f)
			}
		}
		wt.changed = files
		var out strings.Builder
		code := verifyImpact(wt, tb, "main", &out)
		var want []string
		for _, f := range files {
			if g := tb.groupOf(f, nil); !deleted[f] && (g == unmatched || slices.Contains(tb.noRows, g)) {
				want = append(want, f)
			}
		}
		for _, f := range files {
			if named := strings.Contains(out.String(), "- "+f+"（"); named != slices.Contains(want, f) {
				r.Fatalf("%s を名指し=%v（行が無い=%v）\n%s", f, named, slices.Contains(want, f), out.String())
			}
		}
		if (code != 0) != (len(want) > 0) {
			r.Fatalf("終了コード %d（行の無いファイル %v）", code, want)
		}
		p, err := selectPlan(tb, selectInput{files: files, occasion: occasionPR})
		if err != nil || !slices.Contains(p.order, "IA") {
			r.Fatalf("差分があれば IA が選ばれる: %v %v", p.order, err)
		}
	})
}

func TestRealTableSelectsTheImpactAndQuarantineChecksFirstAndLosesNoRowOrTrigger(t *testing.T) {
	tb := realTable(t)
	pool := realPaths(tb)
	empty, err := selectPlan(tb, selectInput{occasion: occasionPR})
	if err != nil || slices.Contains(empty.order, "IA") || slices.Contains(empty.order, "QF") {
		t.Fatalf("空の差分では IA・QF を選ばない: %v %v", empty.order, err)
	}
	rapid.Check(t, func(r *rapid.T) {
		files := rapid.SliceOfNDistinct(rapid.SampledFrom(pool), 1, 5, func(s string) string { return s }).Draw(r, "files")
		p, err := selectPlan(tb, selectInput{files: files, occasion: occasionPR})
		if err != nil || len(p.order) < 2 || p.order[0] != "IA" || p.order[1] != "QF" {
			r.Fatalf("IA・QF が先頭にない: %v %v", p.order, err)
		}
		chosen := func(id string) bool {
			c, _ := find(tb.checks, id)
			return slices.Contains(p.order, id) || (c.CoveredBy != "" && slices.Contains(p.order, c.CoveredBy))
		}
		for _, f := range files {
			rw, _ := find(tb.rows, tb.groupOf(f, nil))
			for _, c := range tb.checks {
				if rw.all && !c.OnlyByTrigger && !chosen(c.ID) {
					r.Fatalf("すべて回す組のファイル %s なのに %s が無い: %v", f, c.ID, p.order)
				}
			}
			for _, e := range rw.entries {
				if hit := !e.gated || e.globs.match(f); hit && !chosen(e.Check) {
					r.Fatalf("%s の行の %s が無い: %v", f, e.Check, p.order)
				}
			}
		}
		for _, tr := range tb.triggers {
			if _, hit := tr.globs.first(files); hit && !chosen(tr.check) {
				r.Fatalf("引き金の検査 %s が無い: %v", tr.check, p.order)
			}
		}
	})
}

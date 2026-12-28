//declscope:core

package checkplan

import (
	"slices"
	"testing"

	"pgregory.net/rapid"
)

func choose(t testing.TB, in selectInput) plan {
	t.Helper()
	if in.occasion == "" {
		in.occasion = occasionPR
	}
	p, err := selectPlan(miniTable(), in)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestSelectTakesTheChecksOfTheFilesGroups(t *testing.T) {
	p := choose(t, selectInput{files: []string{"docs/a.md"}})
	if want := []string{"X"}; !slices.Equal(p.order, want) {
		t.Fatalf("文書だけの差分は X だけ: %v", p.order)
	}
	if p.forcedAll != "" {
		t.Fatalf("すべて回す理由が付いた: %s", p.forcedAll)
	}
}

func TestSelectCoveredCheckIsDroppedWhenParentIsChosen(t *testing.T) {
	p := choose(t, selectInput{files: []string{"src/a.go"}})
	if slices.Contains(p.order, "Y") {
		t.Fatalf("X に含まれる Y は選ばない: %v", p.order)
	}
	if want := []string{"X", "Z", "P", "Q"}; !slices.Equal(p.order, want) {
		t.Fatalf("選んだ検査（引き金の Z と前提の Q を含む）: %v", p.order)
	}
}

func TestSelectGatedEntryNeedsAMatchingFile(t *testing.T) {
	plain := choose(t, selectInput{files: []string{"src/a.ts"}})
	deep := choose(t, selectInput{files: []string{"src/deep/a.ts"}})
	if slices.Contains(plain.order, "W") || !slices.Contains(deep.order, "W") {
		t.Fatalf("if_any の W は deep の下のファイルがあるときだけ: %v / %v", plain.order, deep.order)
	}
}

func TestSelectRunsEverythingForAnAllGroupAndForAnEmptyDiff(t *testing.T) {
	for name, in := range map[string]selectInput{
		"すべて回す組":  {files: []string{"package.json"}},
		"差分が0件":   {},
		"組に当たらない": {files: []string{"stray.bin"}},
	} {
		p := choose(t, in)
		if p.forcedAll == "" || !p.coversAll {
			t.Fatalf("%s: すべて回すはず: %+v", name, p)
		}
		if slices.Contains(p.order, "Z") && len(in.files) == 0 {
			t.Fatalf("引き金だけの Z は差分が無ければ選ばない")
		}
	}
}

func TestSelectDefersChecksBeforeAPROnTheCheckOccasion(t *testing.T) {
	files := []string{"src/deep/a.ts"}
	pr := choose(t, selectInput{files: files})
	atCheck := choose(t, selectInput{files: files, occasion: occasionCheck})
	if !slices.Contains(pr.order, "W") || slices.Contains(atCheck.order, "W") || !slices.Equal(atCheck.deferred, []string{"W"}) {
		t.Fatalf("PR の前だけの W は check では外して持ち越す: %v / %v / %v", pr.order, atCheck.order, atCheck.deferred)
	}
}

func TestSelectAddsChromeChecksOnlyWithAChromeReason(t *testing.T) {
	without := choose(t, selectInput{files: []string{"docs/a.md"}})
	with := choose(t, selectInput{files: []string{"docs/a.md"}, chrome: "Chrome の版が変わった"})
	if slices.Contains(without.order, "C") || !slices.Contains(with.order, "C") {
		t.Fatalf("Chrome を使う検査は版の理由があるときだけ: %v / %v", without.order, with.order)
	}
}

func TestSelectRejectsATableWithoutARowForAGroupOfTheDiff(t *testing.T) {
	tb := table{groups: []group{{ID: "G", Label: "g", globs: newGlobs([]string{"**"}), canon: "g"}}}
	if _, err := selectPlan(tb, selectInput{files: []string{"a"}}); err == nil {
		t.Fatal("行の無い組は黙って通さず誤りにする")
	}
}

func fileNames() *rapid.Generator[string] {
	return rapid.SampledFrom([]string{"docs/a.md", "src/a.ts", "src/deep/b.ts", "x/y.go", "fx/a.json", "misc/z", "README.md", "package.json", "stray.bin"})
}

func TestSelectNeverLosesAChecksOfItsFilesRows(t *testing.T) {
	tb := miniTable()
	rapid.Check(t, func(r *rapid.T) {
		files := rapid.SliceOfNDistinct(fileNames(), 1, 5, func(s string) string { return s }).Draw(r, "files")
		p, err := selectPlan(tb, selectInput{files: files, occasion: occasionPR})
		if err != nil {
			r.Fatal(err)
		}
		for _, f := range files {
			rw, _ := find(tb.rows, tb.groupOf(f, nil))
			if rw.all {
				if !p.coversAll {
					r.Fatalf("すべて回す組のファイル %s があるのに全部は選ばれていない: %v", f, p.order)
				}
				continue
			}
			for _, e := range rw.entries {
				if e.gated {
					continue
				}
				c, _ := find(tb.checks, e.Check)
				chosenByParent := c.CoveredBy != "" && slices.Contains(p.order, c.CoveredBy)
				if !slices.Contains(p.order, e.Check) && !chosenByParent {
					r.Fatalf("%s の行の %s が選ばれていない: %v", f, e.Check, p.order)
				}
			}
		}
	})
}

func TestSelectIsDeterministicAndKeepsTheTableOrder(t *testing.T) {
	tb := miniTable()
	rapid.Check(t, func(r *rapid.T) {
		files := rapid.SliceOfNDistinct(fileNames(), 0, 6, func(s string) string { return s }).Draw(r, "files")
		in := selectInput{files: files, occasion: occasionPR}
		first, err := selectPlan(tb, in)
		second, again := selectPlan(tb, in)
		if err != nil || again != nil {
			r.Fatal(err, again)
		}
		var ids []string
		for _, c := range tb.checks {
			if slices.Contains(first.order, c.ID) {
				ids = append(ids, c.ID)
			}
		}
		if !slices.Equal(first.order, second.order) || !slices.Equal(first.order, ids) {
			r.Fatalf("順が表の順でない・揺れる: %v / %v / %v", first.order, second.order, ids)
		}
	})
}

func TestTableChangesForceAllWhenTheBaseTableIsNotUsable(t *testing.T) {
	now := miniTable()
	for state, want := range map[int]string{baseUnreadable: "base の検査の表を読めない", baseMalformed: "base の検査の表の形が違う"} {
		if change := tableChanges(table{}, state, now, nil, nil); change.forcedAll != want {
			t.Fatalf("%d: %s", state, change.forcedAll)
		}
	}
}

func TestTableChangesForceAllWhenAnOtherKeyChanged(t *testing.T) {
	change := tableChanges(miniTable(), baseReadable, miniTableWith(miniChange{version: "2"}), nil, nil)
	if change.forcedAll != "検査の表の version が変わった" {
		t.Fatalf("%s", change.forcedAll)
	}
}

func TestTableChangesForceAllWhenAnAllGroupChanged(t *testing.T) {
	change := tableChanges(miniTable(), baseReadable, miniTableWith(miniChange{depAsRows: true}), nil, nil)
	if change.forcedAll != "すべて回す組（DEP）の定義が変わった" {
		t.Fatalf("%s", change.forcedAll)
	}
}

func TestTableChangesNameTheChecksOfAChangedRow(t *testing.T) {
	moved := miniTableWith(miniChange{srcRow: []entry{{Check: "Q"}}, srcCanon: "r-src2"})
	change := tableChanges(miniTable(), baseReadable, moved, []string{"src/a.ts"}, []string{"src/a.ts"})
	if change.forcedAll != "" {
		t.Fatalf("すべて回す理由は付かない: %s", change.forcedAll)
	}
	if got := change.reasons["Q"]; !slices.Contains(got, "検査の表の組 SRC が変わった") {
		t.Fatalf("変わった行の検査 Q に理由が付く: %v", change.reasons)
	}
	if got := change.reasons["X"]; !slices.Contains(got, "変える前の検査の表でもこの差分で選ばれていた") {
		t.Fatalf("前の表で選ばれていた検査 X は外さない: %v", change.reasons)
	}
}

func TestTableChangesNameAChangedCheckDefinition(t *testing.T) {
	change := tableChanges(miniTable(), baseReadable, miniTableWith(miniChange{xCanon: "check-x2"}), nil, nil)
	if got := change.reasons["X"]; !slices.Equal(got, []string{"検査の表の X の定義が変わった"}) {
		t.Fatalf("%v", change.reasons)
	}
}

//declscope:core

package checkplan

import (
	"slices"
	"strings"
	"testing"

	"pgregory.net/rapid"
)

func TestGlobsFollowTheTableRules(t *testing.T) {
	cases := []struct {
		glob, path string
		want       bool
	}{
		{"skills/**", "skills/a/b/c.ts", true},
		{"skills/**", "skills", false},
		{"**/AGENTS.md", "AGENTS.md", true},
		{"**/AGENTS.md", "a/b/AGENTS.md", true},
		{"**/AGENTS.md", "a/b/AGENTS.mdx", false},
		{"board/*.md", "board/a.md", true},
		{"board/*.md", "board/sub/a.md", false},
		{"a?c", "abc", true},
		{"a?c", "a/c", false},
		{"go.mod", "go.mod", true},
		{"go.mod", "goxmod", false},
		{"tools/gorules/**", "tools/gorules/rules.go", true},
		{"**/*.go", "internal/x/y.go", true},
	}
	for _, c := range cases {
		if got := newGlobs([]string{c.glob}).match(c.path); got != c.want {
			t.Fatalf("%s と %s: %v（期待 %v）", c.glob, c.path, got, c.want)
		}
	}
}

func TestAGlobWithoutWildcardsMatchesOnlyItself(t *testing.T) {
	segment := rapid.StringMatching(`[a-z0-9._-]{1,8}`)
	rapid.Check(t, func(r *rapid.T) {
		parts := rapid.SliceOfN(segment, 1, 4).Draw(r, "parts")
		path := strings.Join(parts, "/")
		other := rapid.StringMatching(`[a-z0-9._/-]{1,20}`).Draw(r, "other")
		g := newGlobs([]string{path})
		if !g.match(path) || (other != path && g.match(other)) {
			r.Fatalf("%q は自分だけに当たる（%q）", path, other)
		}
	})
}

func TestStarNeverCrossesADirectoryAndDoubleStarAlwaysDoes(t *testing.T) {
	segment := rapid.StringMatching(`[a-z0-9]{1,6}`)
	rapid.Check(t, func(r *rapid.T) {
		parts := rapid.SliceOfN(segment, 2, 5).Draw(r, "parts")
		path := "root/" + strings.Join(parts, "/")
		if newGlobs([]string{"root/*"}).match(path) {
			r.Fatalf("* が階層をまたいだ: %s", path)
		}
		if !newGlobs([]string{"root/**"}).match(path) {
			r.Fatalf("** が当たらない: %s", path)
		}
	})
}

func TestLoadReadsTheRealTable(t *testing.T) {
	tb, err := loadTable("../../../tools/check-plan.json")
	if err != nil {
		t.Fatal(err)
	}
	if tb.baseDefault != "main" || len(tb.groups) == 0 || len(tb.checks) == 0 {
		t.Fatalf("表の中身が読めていない")
	}
	for _, g := range tb.groups {
		if _, ok := find(tb.rows, g.ID); !ok {
			t.Fatalf("組 %s に行が無い", g.ID)
		}
	}
	if r, ok := find(tb.rows, unmatched); !ok || !r.all {
		t.Fatal("UNMATCHED はすべて回す")
	}
	if fx0, _ := find(tb.groups, "FX0"); !fx0.versionOnly {
		t.Fatal("FX0 は見本の版の行だけ")
	}
}

const smallTable = `{"version": 1, "base_default": "main", "no_row_groups": ["B", 7],
 "timing": {"fast_minutes": 3, "theme_minutes": {"light": 9}, "heavy": {"X": 5, "Y": 2.5}},
 "groups": [{"id": "A", "label": "a", "globs": ["a/**"]}, {"id": "B", "label": "b", "globs": ["b"], "only_core_version": true}],
 "checks": [{"id": "X", "label": "x", "commands": [{"cwd": ".", "argv": ["echo", "{base}"]}], "only_by_trigger": true, "pr_only": true, "covered_by": "Y"},
            {"id": "Y", "label": "y", "commands": []}],
 "table": {"UNMATCHED": "all", "B": [], "A": ["X", {"check": "Y", "if_any": ["a/deep/**"]}]},
 "triggers": {"Y": ["**/*.go"]}}`

func TestDecodeKeepsOrderFlagsAndGatedEntries(t *testing.T) {
	tb, err := decodeTable([]byte(smallTable))
	if err != nil {
		t.Fatal(err)
	}
	order := make([]string, 0, len(tb.rows))
	for _, r := range tb.rows {
		order = append(order, r.group)
	}
	if !slices.Equal(order, []string{"UNMATCHED", "B", "A"}) {
		t.Fatalf("table の並びを保つ: %v", order)
	}
	x, _ := find(tb.checks, "X")
	if !x.OnlyByTrigger || !x.BeforePR || x.UsesChrome || x.CoveredBy != "Y" || x.Commands[0].Argv[1] != "{base}" {
		t.Fatalf("検査の欄が読めていない")
	}
	r, _ := find(tb.rows, "A")
	if len(r.entries) != 2 || r.entries[0].gated || !r.entries[1].gated || !r.entries[1].globs.match("a/deep/x") {
		t.Fatal("if_any つきの項目")
	}
	tm := tb.timing
	if tm.fast != 3 || tm.light != 9 || tm.heavyTheme != 40 || len(tm.heavy) != 2 || tm.heavy[1].minutes != 2.5 {
		t.Fatalf("timing の既定と値")
	}
	if !slices.Equal(tb.noRows, []string{"B"}) || tb.others["version"] != "1\n" {
		t.Fatalf("受け皿の組・ほかの欄: %v %v", tb.noRows, tb.others)
	}
}

func TestDecodeRejectsABrokenShape(t *testing.T) {
	for _, text := range []string{`[]`, `{"groups": 1}`, `{"groups": [], "checks": [], "table": {"A": 5}, "triggers": {}}`, `{"groups": [{"label": "x"}], "checks": [], "table": {}, "triggers": {}}`,
		`{"groups": [], "checks": [], "table": {}, "triggers": {"X": "notalist"}}`, `not json`} {
		if _, err := decodeTable([]byte(text)); err == nil {
			t.Fatalf("形の違う表は誤りにする: %s", text)
		}
	}
}

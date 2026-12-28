//declscope:core

package budget

import (
	"bytes"
	"encoding/json"
	"errors"
	"testing"
	"testing/fstest"
	"time"

	"pgregory.net/rapid"
)

func file(text string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(text)} }

func measureOne(t *testing.T, fs fstest.MapFS, it Item, cutover bool) Result {
	t.Helper()
	it.ID = "x"
	res, err := Measure(Env{FS: fs, Table: "t.json", Today: time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC)}, Table{Items: []Item{it}}, cutover)
	if err != nil {
		t.Fatal(err)
	}
	return res[0]
}

func TestCountersOnSmallRepo(t *testing.T) {
	fs := fstest.MapFS{
		"a/x.go":                      file("package a\n\nconst (\n\tA K = \"a\"\n\tB K = \"b\"\n\tC L = \"c\"\n)\n\nconst D K = \"d\"\nconst (\n\tE K = iota\n\tF\n)\n"),
		"a/x_test.go":                 file("package a\n//nolint:foo // WHY: x\n"),
		"a/testdata/y.go":             file("package a\nconst Z K = \"z\"\n"),
		"b/z.go":                      file("package b\n\nvar s = \"//nolint\"\n\n//nolint:unused // WHY: r\nvar u int\n"),
		"doc/a.md":                    file("1\n2\n3"),
		"doc/b.tmpl":                  file("1\n"),
		"doc/c.txt":                   file("1\n2\n"),
		"spec/S.tla":                  file("a\nb\n"),
		"spec/T.tla":                  file("a\n"),
		"go.mod":                      file("module m\n\ngo 1.21\n\nrequire pgregory.net/rapid v1.1.0\n\nrequire (\n\tgolang.org/x/sync v0.10.0\n\tx/y v1 // indirect\n)\n"),
		"tools/p.py":                  file("ruby3 a\nok\nruby3 b\n"),
		"tools/bin.dat":               file("ruby3\x00"),
		"tools/t.json":                file("ruby3\n"),
		"tools/flaky-quarantine.json": file(`{"limits":{},"entries":[{"test":"a","since":"2026-12-10"},{"test":"b","since":"2026-11-01"}]}`),
	}
	tests := []struct {
		name string
		item Item
		want int
	}{
		{"values", Item{Count: "values", Of: "K", In: []string{"a"}}, 5},
		{"lines", Item{Count: "lines", In: []string{"a"}}, 13},
		{"max", Item{Count: "max_file_lines", In: []string{"."}}, 13},
		{"max glob", Item{Count: "max_file_lines", Glob: "**/*.tla"}, 2},
		{"files", Item{Count: "files", Glob: "**/*.tla"}, 2},
		{"text", Item{Count: "text_lines", In: []string{"doc"}}, 4},
		{"nolint", Item{Count: "nolint"}, 2},
		{"requires", Item{Count: "requires", In: []string{"go.mod"}}, 2},
		{"matches", Item{Count: "matches", Pattern: "ruby3", In: []string{"tools"}}, 3},
		{"listed", Item{Count: "listed", Rows: []string{"a", "b"}}, 2},
		{"quarantine", Item{Count: "quarantine", Days: 14}, 2},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := measureOne(t, fs, tc.item, false).Value; got != tc.want {
				t.Fatalf("%s: %d、期待 %d", tc.name, got, tc.want)
			}
		})
	}
	if !measureOne(t, fs, Item{Count: "quarantine", Days: 14}, false).Exceeded {
		t.Fatal("期間を過ぎた隔離があるのに超えた扱いにならない")
	}
}

func TestCutoverRowsAreDeferredUntilFlag(t *testing.T) {
	fs := fstest.MapFS{"a.py": file("x\n")}
	it := Item{Count: "files", Glob: "**/*.py", From: CutoverFrom}
	if r := measureOne(t, fs, it, false); r.Exceeded || !r.Deferred {
		t.Fatalf("切り替えの前は判定を延ばす: %+v", r)
	}
	if r := measureOne(t, fs, it, true); !r.Exceeded || r.Deferred {
		t.Fatalf("切り替えの後は落とす: %+v", r)
	}
}

func TestOnlyFilesGitKnowsAreCounted(t *testing.T) {
	fs := fstest.MapFS{"skills/a.md": file("mark x\n"), "skills/dist/b.js": file("mark y\n")}
	env := Env{FS: fs, Table: "t.json", Listed: map[string]bool{"skills/a.md": true}}
	res, err := Measure(env, Table{Items: []Item{{ID: "x", Count: "matches", Pattern: "mark ", In: []string{"skills"}}}}, true)
	if err != nil || res[0].Value != 1 {
		t.Fatalf("git の無視するファイルは数えない: %+v %v", res, err)
	}
}

func TestUnknownCountIsRejected(t *testing.T) {
	_, err := DecodeTable([]byte(`{"version":1,"items":[{"id":"a","limit":1,"count":"nope"}]}`))
	if !errors.Is(err, errTable) {
		t.Fatalf("知らない count は落とす: %v", err)
	}
	if _, err := DecodeTable([]byte(`{"version":1,"items":[{"id":"a","limit":1,"count":"files","surprise":1}]}`)); err == nil {
		t.Fatal("知らない欄は落とす")
	}
	if _, err := DecodeTable([]byte(`{"version":1,"items":[{"id":"a","count":"files"},{"id":"a","count":"files"}]}`)); err == nil {
		t.Fatal("id の重なりは落とす")
	}
}

func TestExceededIffValueAboveLimit(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		limit := rapid.IntRange(0, 6).Draw(t, "limit")
		rows := rapid.SliceOfN(rapid.StringN(1, 3, 3), 0, 8).Draw(t, "rows")
		fs := fstest.MapFS{}
		res, err := Measure(Env{FS: fs}, Table{Items: []Item{{ID: "r", Limit: limit, Count: "listed", Rows: rows}}}, false)
		if err != nil {
			t.Fatal(err)
		}
		if res[0].Exceeded != (len(rows) > limit) || res[0].Value != len(rows) {
			t.Fatalf("超えた判定が値と上限に従わない: %+v", res[0])
		}
	})
}

func TestMainReportsOverAndJSON(t *testing.T) {
	var out, errs bytes.Buffer
	code := Main([]string{"--root", "../../..", "--json"}, &out, &errs)
	if code != exitOK && code != exitOver {
		t.Fatalf("終了コード %d: %s", code, errs.String())
	}
	var results []Result
	if err := json.Unmarshal(out.Bytes(), &results); err != nil {
		t.Fatalf("JSON を読めない: %v\n%s", err, out.String())
	}
	tb, err := ReadTable(osRepo(), tableRel)
	if err != nil || len(results) != len(tb.Items) {
		t.Fatalf("表の行を全部数える: %d 行、%v", len(results), err)
	}
	seen := map[string]Result{}
	for _, r := range results {
		seen[r.ID] = r
	}
	if seen["hook_lines"].Value != seen["hook_lines"].Limit {
		t.Logf("フックの行数は表の今の値と違う: %+v", seen["hook_lines"])
	}
	if seen["steps"].Value != 8 || seen["lint_suppressions"].Value != 0 {
		t.Fatalf("本物のリポジトリの数え方が合わない: steps=%+v nolint=%+v", seen["steps"], seen["lint_suppressions"])
	}
}

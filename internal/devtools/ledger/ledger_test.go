//declscope:core

package ledger

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"pgregory.net/rapid"
)

const goTest = `package demo

import "testing"

func mark(t *testing.T, id string) {}

func TestHalf(t *testing.T) {
	mark(t, "P-DEMO-01")
	if Half(4) != 2 {
		t.Fatal("half")
	}
}
`

const goSource = "package demo\n\nfunc Half(n int) int { return n / 2 }\n"

func ledgerJSON1(minCases string) string {
	return `{"properties":[{"id":"P-DEMO-01","claim":"半分にする","kind":"core","test":"demo/demo_properties_test.go::TestHalf","min_cases":` + minCases +
		`,"guards":["demo/demo.go"],"origin":"半分にならない不具合があった"}]}`
}

func newRepo(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for rel, body := range files {
		full := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "-A"}, {"-c", "user.name=t", "-c", "user.email=t@t", "commit", "-qm", "base"}} {
		if code, out := sh(dir, append([]string{"git"}, args...)...); code != 0 {
			t.Fatal(out)
		}
	}
	return dir
}

func demoFiles() map[string]string {
	return map[string]string{
		"tools/property-ledger/demo.json":      ledgerJSON1("5"),
		"tools/property-ledger/retired.json":   `{"retired":[]}`,
		"demo/demo_properties_test.go":         goTest,
		"demo/demo.go":                         goSource,
		"go.mod":                               "module demo\n\ngo 1.21\n",
		"tools/check-plan.json":                "{}",
		"tools/property-ledger/mutants/m.json": `{"mutants":[]}`,
	}
}

func verifyProblems(root string) []string {
	var out []string
	for _, p := range Verify(root, "HEAD", false, noExec) {
		if !strings.HasPrefix(p, "G5 ") {
			out = append(out, p)
		}
	}
	return out
}

func TestGoTestsAreCheckedLikePython(t *testing.T) {
	cases := []struct {
		name, rel string
		change    func(string) string
		want      string
	}{
		{"変更なし", "demo/demo.go", func(s string) string { return s }, ""},
		{"min_cases を減らす", "tools/property-ledger/demo.json", func(s string) string { return strings.Replace(s, `"min_cases":5`, `"min_cases":2`, 1) }, "G2 P-DEMO-01: min_cases が減った（5 から 2）"},
		{"skip を足す", "demo/demo_properties_test.go", func(s string) string { return strings.Replace(s, "if Half", "t.Skip(\"x\")\n\tif Half", 1) }, "G3 P-DEMO-01: skip・expectedFailure が入っている（Skip）"},
		{"記号を外す", "demo/demo_properties_test.go", func(s string) string { return strings.Replace(s, `mark(t, "P-DEMO-01")`, `mark(t, "P-DEMO-02")`, 1) }, "G3 P-DEMO-01: TestHalf が記号 P-DEMO-01 の文字列を使っていない"},
		{"base の名前を作り直す", "demo/demo_properties_test.go", func(s string) string { return s + "\nfunc TestHalf2(t *testing.T) {}\n" }, ""},
		{"テストの関数が消える", "demo/demo_properties_test.go", func(s string) string { return strings.Replace(s, "TestHalf", "TestHalves", 1) }, "G3 P-DEMO-01: demo/demo_properties_test.go に TestHalf が無い"},
		{"名前が守りの型でない", "demo/demo_properties_test.go", func(s string) string { return s }, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := newRepo(t, demoFiles())
			edit0 := tc.change
			data, err := os.ReadFile(filepath.Join(root, tc.rel))
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, tc.rel), []byte(edit0(string(data))), 0o644); err != nil {
				t.Fatal(err)
			}
			got := strings.Join(verifyProblems(root), "\n")
			if (tc.want == "") != (got == "") || (tc.want != "" && !strings.Contains(got, tc.want)) {
				t.Fatalf("期待 %q、実際:\n%s", tc.want, got)
			}
		})
	}
}

func TestRemovedRowAndRebindingAreStopped(t *testing.T) {
	root := newRepo(t, demoFiles())
	if err := os.WriteFile(filepath.Join(root, "tools/property-ledger/demo.json"), []byte(`{"properties":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(verifyProblems(root), "\n"); !strings.Contains(got, "G2 P-DEMO-01: base にある記載が消えた") {
		t.Fatalf("消した記載を止める: %s", got)
	}
	root = newRepo(t, demoFiles())
	if err := os.WriteFile(filepath.Join(root, "demo/demo_properties_test.go"), []byte(strings.Replace(goTest, "import \"testing\"", "import \"testing\"\n\nvar Added = 1", 1)+"\nvar Added = 2\n"), 0o644); err == nil {
		got := strings.Join(verifyProblems(root), "\n")
		if strings.Contains(got, "G3") {
			t.Fatalf("新しい名前は止めない: %s", got)
		}
	}
	redefined := strings.Replace(goTest, "func TestHalf", "func Helper() {}\n\nfunc TestHalf", 1)
	first := newRepo(t, map[string]string{"demo/demo_properties_test.go": redefined})
	if err := os.WriteFile(filepath.Join(first, "demo/demo_properties_test.go"), []byte(redefined+"\nvar _ = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := goLangRebinding(redefined, strings.Replace(redefined, "func Helper() {}", "", 1)); len(got) != 1 || !strings.Contains(got[0], "Helper") {
		t.Fatalf("消された名前を見つける: %v", got)
	}
}

func goLangRebinding(oldSource, newSource string) []string {
	return goLang{}.rebinding(oldSource, newSource)
}

func TestMutantsRunAgainstRealGoTests(t *testing.T) {
	files := demoFiles()
	files["tools/property-ledger/mutants/m.json"] = `{"mutants":[{"id":"P-DEMO-01","file":"demo/demo.go","find":"n / 2","replace":"n / 3"}]}`
	root := newRepo(t, files)
	var out strings.Builder
	if problems := RunAll(&out, RealExec, root, "", nil); len(problems) != 0 {
		t.Fatalf("直しを戻した変異で落ちる: %v", problems)
	}
	if !strings.Contains(out.String(), "P-DEMO-01 変異1: 落ちた（合格）") {
		t.Fatalf("進みの表示: %q", out.String())
	}
	files["tools/property-ledger/mutants/m.json"] = `{"mutants":[{"id":"P-DEMO-01","file":"demo/demo.go","find":"n / 2","replace":"n/2"}]}`
	root = newRepo(t, files)
	if problems := RunAll(&strings.Builder{}, RealExec, root, "", nil); len(problems) != 1 || !strings.Contains(problems[0], "生き残った") {
		t.Fatalf("落ちない変異は生き残りとして出す: %v", problems)
	}
	files["tools/property-ledger/mutants/m.json"] = `{"mutants":[{"id":"P-DEMO-01","file":"demo/demo.go","find":"n / 2","replace":"panic(1)"}]}`
	root = newRepo(t, files)
	if problems := RunAll(&strings.Builder{}, RealExec, root, "", nil); len(problems) != 1 || !strings.Contains(problems[0], "panic") {
		t.Fatalf("落とす文を含む変異は断る: %v", problems)
	}
}

func TestBaseVersionRunsOnlyWhenGateChanged(t *testing.T) {
	files := demoFiles()
	files[gateDir+"/main.go"] = "package ledger\n"
	root := newRepo(t, files)
	var calls [][]string
	run := func(dir string, stdin []byte, argv ...string) (int, string) {
		calls = append(calls, argv)
		if argv[0] == "go" {
			return 1, "落ちた\nその理由"
		}
		return 0, ""
	}
	g := Git{Root: root}
	mb, _ := g.mergeBase("HEAD")
	if got := baseVersion(root, g, mb, "G7 落ちた:\n%s", []string{"property", "verify"}, run); len(got) != 0 || len(calls) != 0 {
		t.Fatalf("道具が同じなら base の版を回さない: %v %v", got, calls)
	}
	if err := os.WriteFile(filepath.Join(root, gateDir, "main.go"), []byte("package ledger\n// 弱めた\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := baseVersion(root, g, mb, "G7 落ちた:\n%s", []string{"property", "verify", "--base", "HEAD"}, run)
	if len(got) != 1 || !strings.Contains(got[0], "その理由") {
		t.Fatalf("道具が違い base の版が落ちたら問題にする: %v", got)
	}
	last := strings.Join(calls[len(calls)-1], " ")
	if !strings.Contains(last, "go run ./cmd/loopctl dev ledger property verify --base HEAD --root "+root+" --no-base-run") {
		t.Fatalf("base の版の起こし方: %s", last)
	}
}

type fakeRunner struct {
	baseline string
	kills    map[string]string
}

func (f fakeRunner) Resolve(id string) (*guard, string) {
	if id == "none" {
		return nil, "どこにも無い"
	}
	form := "property"
	if strings.HasPrefix(id, "ex") {
		form = "example"
	}
	return &guard{id: id, form: form}, ""
}
func (f fakeRunner) Baseline(*guard) string { return f.baseline }
func (f fakeRunner) Kills(g *guard, m Record) string {
	return f.kills[g.id+"|"+pyText(m["find"])]
}
func (f fakeRunner) Unloadable(path string) string {
	if strings.HasPrefix(path, "docs/") {
		return "写しに入らない"
	}
	return ""
}

func entry(id, kind string, guards []any, finds ...string) Record {
	revert := make([]any, 0, len(finds))
	for _, f := range finds {
		revert = append(revert, Record{"file": "src/a.go", "find": json.Number("0").String() + f, "replace": "x"})
	}
	loc := []any{"src/a.go:3"}
	return Record{"id": id, "kind": kind, "severity": "高", "origin": Record{"pr": json.Number("1")}, "location": loc, "summary": "s", "guards": guards, "revert": revert}
}

func ledgerOf1(entries ...Record) Ledger {
	l := Ledger{kinds: map[string]Record{"k": {"id": "k", "name": "n", "definition": "d"}}, kindOrder: []string{"k"}, checks: map[string]Record{}, present: true}
	l.entries = entries
	return l
}

func guardRef(id, scope string) any { return Record{"id": id, "scope": scope} }

func TestFindingsJudgeNeedsGuardsThatKillTheRevert(t *testing.T) {
	base := ledgerOf1()
	good := entry("F-A-01", "k", []any{guardRef("P-X-01", "site")}, "a")
	fr := fakeRunner{kills: map[string]string{}}
	if got := judge(base, ledgerOf1(good), []string{"F-A-01"}, true, fr, nil); len(got) != 0 {
		t.Fatalf("守りが落とすなら合格: %v", got)
	}
	fr.kills["P-X-01|0a"] = "生き残った"
	if got := judge(base, ledgerOf1(good), []string{"F-A-01"}, true, fr, nil); len(got) != 1 || !strings.HasPrefix(got[0], "FL4 項目 F-A-01: 守り P-X-01 が直しを戻した変異1で落ちない") {
		t.Fatalf("生き残る守りを FL4 で落とす: %v", got)
	}
	missing := entry("F-A-02", "k", []any{guardRef("none", "site")}, "a")
	if got := judge(base, ledgerOf1(missing), nil, false, fr, nil); len(got) != 1 || !strings.Contains(got[0], "守り none を引けない（どこにも無い）") {
		t.Fatalf("引けない守り: %v", got)
	}
	fr.baseline = "通らない"
	if got := judge(base, ledgerOf1(good), nil, false, fr, nil); len(got) != 1 || !strings.Contains(got[0], "変異の前に通らない（通らない）") {
		t.Fatalf("変異の前に通らない守り: %v", got)
	}
}

func TestSecondOfAKindNeedsAKindWideGuard(t *testing.T) {
	first := entry("F-A-01", "k", []any{guardRef("P-X-01", "site")}, "a")
	second := entry("F-A-02", "k", []any{guardRef("P-X-02", "site")}, "b")
	fr := fakeRunner{kills: map[string]string{}}
	got := judge(ledgerOf1(first), ledgerOf1(first, second), []string{"F-A-02"}, true, fr, nil)
	if len(got) != 1 || !strings.HasPrefix(got[0], "FL5 項目 F-A-02: 種類 k は台帳に 2 件目なので") {
		t.Fatalf("2件目は種類ごとの守りを求める: %v", got)
	}
	second["guards"] = []any{guardRef("P-X-02", "kind")}
	if got := judge(ledgerOf1(first), ledgerOf1(first, second), []string{"F-A-02"}, true, fr, nil); len(got) != 0 {
		t.Fatalf("種類ごとの守りが両方を落とすなら合格: %v", got)
	}
	fr.kills["P-X-02|0a"] = "生き残った"
	if got := judge(ledgerOf1(first), ledgerOf1(first, second), []string{"F-A-02"}, true, fr, nil); len(got) != 1 || !strings.Contains(got[0], "種類ごとの守り P-X-02 が、同じ種類の F-A-01 の直しを戻した変異1で落ちない") {
		t.Fatalf("種類ごとの守りが前の項目の変異を落とさない: %v", got)
	}
}

func TestFindingsKeptClaimedAndUnloadable(t *testing.T) {
	a := entry("F-A-01", "k", []any{guardRef("P-X-01", "site")}, "a")
	if got := keptProblems(ledgerOf1(a), ledgerOf1()); len(got) != 1 || !strings.Contains(got[0], "FL2 項目 F-A-01: base にある項目が消えた") {
		t.Fatalf("消えた項目: %v", got)
	}
	changed := entry("F-A-01", "k", []any{guardRef("P-X-01", "site")}, "a")
	changed["summary"] = "別の文"
	if got := keptProblems(ledgerOf1(a), ledgerOf1(changed)); len(got) != 1 || !strings.Contains(got[0], "summary が変わった") {
		t.Fatalf("変わった項目: %v", got)
	}
	if got := claimProblems([]string{"F-A-09"}, true, []Record{a}); len(got) != 2 {
		t.Fatalf("本文と足した項目の食い違いは両方向で出す: %v", got)
	}
	ids, problems := BodyIDs("- 直した指摘（台帳の id）: F-A-01（説明 F-Z-9）、F-B-02\n  F-C-03\nほかの行 F-D-04\n")
	if len(problems) != 0 || strings.Join(ids, ",") != "F-A-01,F-C-03" {
		t.Fatalf("本文の id: %v %v", ids, problems)
	}
	if _, problems := BodyIDs("直した指摘（台帳の id）: a\n直した指摘（台帳の id）: b\n"); len(problems) != 1 {
		t.Fatalf("欄が2か所なら断る: %v", problems)
	}
	paths, problems := BodyUnloadable("守りを載せられない場所の高の指摘: `docs/a.md:3`\n")
	if len(problems) != 0 || len(paths) != 1 || paths[0] != "docs/a.md" {
		t.Fatalf("載せられない場所: %v %v", paths, problems)
	}
	if got := unloadableProblems([]string{"src/a.go", "docs/b.md"}, fakeRunner{}, map[string]bool{"x": true}, true); len(got) != 2 {
		t.Fatalf("載せられる場所と、変えていない場所は断る: %v", got)
	}
	if got := placeProblems(entryAt("docs/a.md"), fakeRunner{}); len(got) != 1 || !strings.HasPrefix(got[0], "FL7 項目 F-A-01") {
		t.Fatalf("載せられない場所: %v", got)
	}
}

func entryAt(place string) Record {
	e := entry("F-A-01", "k", []any{guardRef("P-X-01", "site")}, "a")
	e["location"] = []any{place}
	return e
}

func TestShapeProblemsRefuseWeakEntries(t *testing.T) {
	bad := entry("F-A-01", "k", []any{guardRef("P-X-01", "site")}, "a")
	bad["severity"] = "中"
	bad["revert"] = []any{Record{"file": "tests/test_a.py", "find": "a", "replace": "b"}}
	got := strings.Join(shapeProblems(ledgerOf1(bad)), "\n")
	for _, want := range []string{"台帳に載せるのは深刻度が高の指摘だけ", "revert の file tests/test_a.py は、location に挙げた直しの場所のファイルにする", "location の src/a.go を戻す変異が revert に無い"} {
		if !strings.Contains(got, want) {
			t.Fatalf("%q が出ない:\n%s", want, got)
		}
	}
}

func TestTableOrderKeepsTheKeyOrder(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		keys := rapid.SliceOfNDistinct(rapid.StringMatching(`[A-Z][A-Z0-9]{0,3}`), 0, 8, func(s string) string { return s }).Draw(t, "keys")
		values := []string{`"all"`, `["U1",{"check":"M1","if_any":["a/**"]}]`, `[]`, `{"x":[1,2]}`, `3`}
		items := make([]string, 0, len(keys))
		for i, k := range keys {
			items = append(items, fmt.Sprintf("%q:%s", k, values[i%len(values)]))
		}
		doc := `{"checks":[],"table":{` + strings.Join(items, ",") + "}}"
		got := tableOrder(doc)
		if len(keys) == 0 {
			got = nil
		}
		if strings.Join(got, ",") != strings.Join(keys, ",") {
			t.Fatalf("表の組の順が変わった: %v → %v\n%s", keys, got, doc)
		}
	})
}

func TestSameValueIsASymmetricEquivalence(t *testing.T) {
	gen := rapid.OneOf(rapid.Just[any](json.Number("1")), rapid.Just[any](json.Number("1.0")), rapid.Just[any]("a"), rapid.Just[any](nil), rapid.Just[any]([]any{json.Number("2")}))
	rapid.Check(t, func(t *rapid.T) {
		a, b := gen.Draw(t, "a"), gen.Draw(t, "b")
		if sameValue(a, b) != sameValue(b, a) || !sameValue(a, a) {
			t.Fatalf("等しさが対称でない: %v %v", a, b)
		}
	})
}

func TestBodyIDsAreFoundWhateverSurrounds(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		ids := rapid.SliceOfNDistinct(rapid.StringMatching(`F-[A-Z0-9]{1,3}-[0-9]{2}`), 1, 5, func(s string) string { return s }).Draw(t, "ids")
		got, problems := BodyIDs("- 直した指摘（台帳の id）: " + strings.Join(ids, "、") + "（注 F-NOT-99）\n")
		sort.Strings(ids)
		if len(problems) != 0 || strings.Join(got, ",") != strings.Join(ids, ",") {
			t.Fatalf("本文の id を取り違えた: %v → %v", ids, got)
		}
	})
}

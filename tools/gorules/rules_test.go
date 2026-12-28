package main

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

type expectation struct {
	Rule    string   `json:"rule"`
	Count   *int     `json:"count"`
	Support []string `json:"support"`
	Typed   bool     `json:"typed"`
}

func sampleConfig(rule string) Config {
	cfg := DefaultConfig()
	switch rule {
	case "comment-why":
		cfg.NolintBudget = map[string]map[string]int{"nolint.go": {"gocritic": 1}}
	case "record-exec":
		cfg.RecordPorts = []string{"sample/application.Store"}
	case "read-port-no-writes":
		cfg.ReadPorts = []string{"sample/application.Query"}
	case "paired-call":
		cfg.CallPairs = []CallPair{{Port: "sample/application.Lock", Begin: "Acquire", End: "Release"}}
	case "dep-allowlist":
		deps, err := loadDepguardAllow(filepath.Join("..", ".."))
		if err != nil || deps == nil {
			panic("リポジトリの .golangci.yml から許す一覧を読めない")
		}
		cfg.AllowedDeps = deps
	case "type-suffix":
		cfg.TypeSuffixAllow = []string{"SpecialInfo"}
	}
	return cfg
}

func goFiles(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(path, ".go") {
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			out = append(out, filepath.ToSlash(rel))
		}
		return nil
	})
	if err != nil {
		t.Fatalf("%s を歩けない: %v", root, err)
	}
	return out
}

//declscope:shared
func writeFiles(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for rel, body := range files {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

//declscope:shared
func byRule(vs []Violation, rule string) []Violation {
	var out []Violation
	for _, v := range vs {
		if v.Rule == rule {
			out = append(out, v)
		}
	}
	return out
}

func TestEveryRuleHasHitMissAndExpect(t *testing.T) {
	known := map[string]bool{"golangci": true, "declscope": true}
	for _, r := range Rules {
		known[r.ID] = true
		for _, kind := range []string{"hit", "miss"} {
			dir := filepath.Join("testdata", r.ID, kind)
			if _, err := os.Stat(dir); err != nil {
				t.Errorf("%s: %s が無い（止める見本と通す見本を testdata に置く）", r.ID, kind)
				continue
			}
			if len(goFiles(t, dir)) == 0 {
				t.Errorf("%s: %s に .go が無い", r.ID, kind)
			}
		}
		if _, err := os.Stat(filepath.Join("testdata", r.ID, "expect.json")); err != nil {
			t.Errorf("%s: expect.json が無い", r.ID)
		}
	}
	entries, err := os.ReadDir("testdata")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if !known[e.Name()] {
			t.Errorf("testdata/%s は Rules に無い規則の見本", e.Name())
		}
	}
}

func TestHitSamplesAllFireAndMissSamplesStayQuiet(t *testing.T) {
	for _, r := range Rules {
		r := r
		t.Run(r.ID, func(t *testing.T) {
			t.Parallel()
			data, err := os.ReadFile(filepath.Join("testdata", r.ID, "expect.json"))
			if err != nil {
				t.Fatalf("expect.json を読めない: %v", err)
			}
			var want expectation
			if err := json.Unmarshal(data, &want); err != nil {
				t.Fatalf("expect.json を解けない: %v", err)
			}
			if want.Rule != r.ID {
				t.Fatalf("expect.json の rule が %q（期待 %q）", want.Rule, r.ID)
			}
			cfg := sampleConfig(r.ID)
			hitRoot := filepath.Join("testdata", r.ID, "hit")
			hits := map[string]int{}
			total := 0
			for _, v := range Lint(hitRoot, cfg) {
				if v.Rule == loadRule && want.Typed {
					t.Errorf("hit が型を決められない（見本は型検査を通る形で書く）: %s", v)
				}
				if v.Rule == r.ID {
					hits[v.Path]++
					total++
				}
			}
			for _, support := range want.Support {
				if _, err := os.Stat(filepath.Join(hitRoot, filepath.FromSlash(support))); err != nil {
					t.Errorf("support の %s が hit に無い", support)
				}
			}
			for _, file := range goFiles(t, hitRoot) {
				if inSet(want.Support, file) {
					continue
				}
				if hits[file] == 0 {
					t.Errorf("hit/%s で %s が鳴らない（検査が壊れているか、抜け道がある）", file, r.ID)
				}
			}
			if want.Count != nil && total != *want.Count {
				t.Errorf("hit の %s が %d 件（期待 %d 件）", r.ID, total, *want.Count)
			}
			for _, v := range Lint(filepath.Join("testdata", r.ID, "miss"), cfg) {
				if v.Rule == r.ID || v.Rule == loadRule {
					t.Errorf("miss で鳴った（当たってはいけない例）: %s", v)
				}
			}
		})
	}
}

func TestRepositoryHasNoViolations(t *testing.T) {
	for _, v := range Lint(filepath.Join("..", ".."), DefaultConfig()) {
		t.Errorf("%s", v)
	}
}

func TestNoGoSourcesMeansNoViolations(t *testing.T) {
	root := writeFiles(t, map[string]string{"README.md": "Go のソースは無い\n"})
	if vs := Lint(root, DefaultConfig()); len(vs) != 0 {
		t.Errorf("Go の無い根で違反が出た: %v", vs)
	}
}

func TestNolintWithReasonStillStopsBeyondTheBudget(t *testing.T) {
	root := writeFiles(t, map[string]string{
		"go.mod": "module sample\n\ngo 1.21\n",
		"x.go":   "package sample\n\nfunc A() int {\n\treturn 1 //nolint:gocritic // WHY: 1つ目\n}\n\nfunc B() int {\n\treturn 2 //nolint:gocritic // WHY: 2つ目\n}\n",
	})
	cfg := DefaultConfig()
	cfg.NolintBudget = map[string]map[string]int{"x.go": {"gocritic": 1}}
	got := byRule(Lint(root, cfg), "comment-why")
	if len(got) != 1 || got[0].Line != 8 {
		t.Errorf("予算1で2つ目の //nolint だけが鳴るはず: %v", got)
	}
}

func TestNolintWithinBudgetSilencesOnlyTheNamedRuleOnItsLineOrTheNext(t *testing.T) {
	src := strings.Join([]string{
		"package sample",
		"",
		"import \"errors\"",
		"",
		"func A(err error) error {",
		"\treturn errors.New(err.Error()) //nolint:error-wrap // WHY: 同じ行を外す",
		"}",
		"",
		"func B(err error) error {",
		"\t//nolint:error-wrap // WHY: 次の行を外す",
		"\treturn errors.New(err.Error())",
		"}",
		"",
		"func C(err error) error {",
		"\treturn errors.New(err.Error()) //nolint:error-wrap // WHY: 予算の外 STAYS",
		"}",
		"",
		"func D(err error) error {",
		"\treturn errors.New(err.Error()) //nolint:clock // WHY: 別の規則 STAYS",
		"}",
		"",
		"func E(err error) error {",
		"\treturn errors.New(err.Error()) //nolint:error-wrap STAYS",
		"}",
		"",
		"func F(err error) error {",
		"\treturn errors.New(err.Error()) //nolint:comment-why,error-wrap // WHY: 自分の予算超えを外そうとする STAYS",
		"}",
		"",
	}, "\n")
	root := writeFiles(t, map[string]string{"go.mod": "module sample\n\ngo 1.21\n", "x.go": src})
	cfg := DefaultConfig()
	cfg.NolintBudget = map[string]map[string]int{"x.go": {"error-wrap": 2, "clock": 1, "comment-why": 1}}
	want := map[int]bool{}
	for i, line := range strings.Split(src, "\n") {
		if strings.Contains(line, "STAYS") {
			want[i+1] = true
		}
	}
	vs := Lint(root, cfg)
	got := map[int]bool{}
	for _, v := range byRule(vs, "error-wrap") {
		got[v.Line] = true
	}
	for line := range want {
		if !got[line] {
			t.Errorf("%d 行の error-wrap は外れてはいけない（予算の外・別の規則・理由の無い //nolint）: %v", line, vs)
		}
	}
	for line := range got {
		if !want[line] {
			t.Errorf("%d 行の error-wrap は予算の内で理由のある //nolint が外すはず: %v", line, vs)
		}
	}
	overBudget := false
	for _, v := range byRule(vs, "comment-why") {
		overBudget = overBudget || (v.Line == 27 && strings.Contains(v.Message, "//nolint:error-wrap の予算"))
	}
	if !overBudget {
		t.Errorf("//nolint:comment-why は自分の予算超えの違反を外してはいけない: %v", vs)
	}
}

func TestEmptyRecordPortsStaysQuietUntilRecordPortPackageAppears(t *testing.T) {
	root := writeFiles(t, map[string]string{
		"go.mod":                         "module app\n\ngo 1.21\n",
		"app.go":                         "package app\n\nfunc Run() int { return 0 }\n",
		"internal/harness/domain/run.go": "package domain\n\ntype Run struct{ ID string }\n",
		"internal/platform/platform.go":  "package platform\n\nfunc Name() string { return \"x\" }\n",
		"internal/hooks/shlex/shlex.go":  "package shlex\n\nfunc Split(s string) []string { return nil }\n",
	})
	if got := byRule(Lint(root, DefaultConfig()), "record-exec"); len(got) != 0 {
		t.Errorf("記録の口のパッケージが無い間は、RecordPorts が空でも鳴らないはず: %v", got)
	}
}

func TestEmptyRecordPortsStaysQuietWhileOnlyLayersExist(t *testing.T) {
	for _, path := range []string{"internal/harness/application/ports.go", "internal/harness/infrastructure/store/store.go", "internal/harness/interface/cli/cli.go"} {
		root := writeFiles(t, map[string]string{
			"go.mod":                         "module app\n\ngo 1.21\n",
			"internal/harness/domain/run.go": "package domain\n\ntype Run struct{ ID string }\n",
			path:                             "package x\n\nfunc Save() error { return nil }\n",
		})
		if got := byRule(Lint(root, DefaultConfig()), "record-exec"); len(got) != 0 {
			t.Errorf("記録の口のパッケージが無ければ、%s があっても鳴らないはず: %v", path, got)
		}
	}
}

func TestEmptyRecordPortsSamplesStopOnlyWithRecordPortPackage(t *testing.T) {
	dir := filepath.Join("testdata", "record-exec", "port-unnamed")
	got := Lint(filepath.Join(dir, "hit"), DefaultConfig())
	if hits := byRule(got, "record-exec"); len(hits) != 1 || hits[0].Path != "application/record/store.go" {
		t.Errorf("記録の口のパッケージがあって RecordPorts が空なら、口のパッケージのファイルで1件鳴るはず（口を通さずに書く記録を見張れない）: %v", got)
	}
	for _, v := range Lint(filepath.Join(dir, "miss"), DefaultConfig()) {
		if v.Rule == "record-exec" || v.Rule == loadRule {
			t.Errorf("記録の口のパッケージがまだ無い木で鳴った: %s", v)
		}
	}
}

func TestRecordPortPackagesMatchFolderSuffix(t *testing.T) {
	root := writeFiles(t, map[string]string{
		"go.mod": "module app\n\ngo 1.21\n",
		"internal/harness/application/record/store.go": "package record\n\ntype Store interface{ Append(string) error }\n",
	})
	if got := byRule(Lint(root, DefaultConfig()), "record-exec"); len(got) != 1 || got[0].Path != "internal/harness/application/record/store.go" {
		t.Errorf("RecordPortPackages はフォルダの末尾で照らし、深い所の口のパッケージでも鳴るはず: %v", got)
	}
	cfg := DefaultConfig()
	cfg.RecordPortPackages = []string{"application/journal"}
	if got := byRule(Lint(root, cfg), "record-exec"); len(got) != 0 {
		t.Errorf("RecordPortPackages に無いフォルダでは鳴らないはず: %v", got)
	}
}

func TestOutputNamesFileLineAndRule(t *testing.T) {
	root := writeFiles(t, map[string]string{
		"go.mod":               "module app\n\ngo 1.21\n",
		"domain/clock_read.go": "package domain\n\nimport \"time\"\n\nfunc Stamp() time.Time { return time.Now() }\n",
	})
	var out bytes.Buffer
	if code := run([]string{"-root", root}, &out); code != 1 {
		t.Errorf("違反があれば終了コード1のはず: %d", code)
	}
	if !regexp.MustCompile(`(?m)^domain/clock_read\.go:5: \[clock\] `).MatchString(out.String()) {
		t.Errorf("出力にファイル・行・規則名が出ない:\n%s", out.String())
	}
}

func TestLintModuleRequiresNothing(t *testing.T) {
	data, err := os.ReadFile("go.mod")
	if err != nil {
		t.Fatal(err)
	}
	if regexp.MustCompile(`(?m)^\s*require\b`).Match(data) {
		t.Errorf("lint のモジュールが外の依存を持っている（標準ライブラリだけで書く）:\n%s", data)
	}
}

func TestEveryRuleHasFix(t *testing.T) {
	for _, r := range Rules {
		if fixOf(r.ID) == "" {
			t.Errorf("%s の直し方が Fixes に無い", r.ID)
		}
	}
}

func TestWordsSplitsCamelCaseAndAcronyms(t *testing.T) {
	cases := map[string][]string{
		"SaveToDatabase": {"save", "to", "database"},
		"DBStore":        {"db", "store"},
		"S3Store":        {"s3", "store"},
		"load":           {"load"},
		"HTTPServer2":    {"http", "server2"},
	}
	for in, want := range cases {
		got := words(in)
		if strings.Join(got, "|") != strings.Join(want, "|") {
			t.Errorf("words(%q) = %v（期待 %v）", in, got, want)
		}
	}
}

func TestUnresolvedReadPortIsReported(t *testing.T) {
	root := writeFiles(t, map[string]string{
		"go.mod":               "module sample\n\ngo 1.21\n",
		"application/query.go": "package application\n\ntype Query interface{ Load() string }\n",
	})
	cfg := DefaultConfig()
	cfg.ReadPorts = []string{"sample/application.Missing"}
	if got := byRule(Lint(root, cfg), "read-port-no-writes"); len(got) != 1 {
		t.Errorf("見つからない名指しは1件鳴るはず: %v", got)
	}
}

func TestBrokenGlossaryFailsLoadInsteadOfGoingQuiet(t *testing.T) {
	for name, body := range map[string]string{"壊れた JSON": "{\"terms\": [", "形が違う": "[1, 2]"} {
		root := writeFiles(t, map[string]string{
			"go.mod":                    "module sample\n\ngo 1.21\n",
			"a.go":                      "package sample\n\nfunc Stage() int { return 1 }\n",
			"tools/glossary/terms.json": body,
		})
		got := byRule(Lint(root, DefaultConfig()), loadRule)
		if len(got) != 1 || got[0].Path != "tools/glossary/terms.json" {
			t.Errorf("%s: terms.json を読めなければ [load] で1件落ちるはず: %v", name, got)
		}
	}
}

func TestMissingGlossaryStaysQuiet(t *testing.T) {
	root := writeFiles(t, map[string]string{
		"go.mod": "module sample\n\ngo 1.21\n",
		"a.go":   "package sample\n\nfunc Stage() int { return 1 }\n",
	})
	if got := Lint(root, DefaultConfig()); len(byRule(got, "glossary-names")) != 0 || len(byRule(got, loadRule)) != 0 {
		t.Errorf("terms.json が無い根では用語集の規則は何も止めないはず: %v", got)
	}
}

func TestDepguardListMustEndWithAnchor(t *testing.T) {
	root := writeFiles(t, map[string]string{
		"go.mod":        "module sample\n\ngo 1.21\n",
		"a.go":          "package sample\n",
		".golangci.yml": "linters:\n  settings:\n    depguard:\n      rules:\n        main:\n          allow:\n            - $gostd\n            - github.com/spf13/cobra\n",
	})
	got := byRule(Lint(root, DefaultConfig()), loadRule)
	if len(got) != 1 || got[0].Path != ".golangci.yml" || !strings.Contains(got[0].Message, "github.com/spf13/cobra") {
		t.Errorf("末尾に $ も / も無い許す一覧は [load] で落ちるはず: %v", got)
	}
}

func TestLoadFailureInOnlyOneOSIsNotMergedAway(t *testing.T) {
	t.Parallel()
	root := writeFiles(t, map[string]string{
		"go.mod":       "module sample\n\ngo 1.21\n",
		"a.go":         "package sample\n\nimport \"syscall\"\n\nvar _ = syscall.SIGUSR1\n",
		"b_windows.go": "package sample\n",
	})
	got := byRule(Lint(root, DefaultConfig()), loadRule)
	if len(got) == 0 || got[0].Path != "a.go" {
		t.Errorf("windows だけで型を決められない a.go の [load] は、他の OS で出なくても残るはず: %v", got)
	}
}

func TestOSSpecificFilesGiveLoadViolationsWithoutPaddingFiles(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		files map[string]string
	}{
		"unix だけの helper を呼ぶ": {map[string]string{
			"go.mod":    "module sample\n\ngo 1.21\n",
			"h_unix.go": "//go:build !windows\n\npackage sample\n\nfunc helper() int { return 1 }\n",
			"a.go":      "package sample\n\nfunc init() { _ = helper() }\n",
		}},
		"windows に無い syscall の名前": {map[string]string{
			"go.mod": "module sample\n\ngo 1.21\n",
			"a.go":   "package sample\n\nimport \"syscall\"\n\nvar _ = syscall.SIGUSR1\n",
		}},
	}
	for name, c := range cases {
		name, c := name, c
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := byRule(Lint(writeFiles(t, c.files), DefaultConfig()), loadRule)
			if len(got) == 0 || got[0].Path != "a.go" {
				t.Errorf("空のファイルを足さなくても、どれかの OS の読み込みで [load] が出るはず: %v", got)
			}
		})
	}
}

func TestImportCFileWithPureGoFallbackIsNotADoubleDeclaration(t *testing.T) {
	t.Parallel()
	root := writeFiles(t, map[string]string{
		"go.mod":     "module sample\n\ngo 1.21\n",
		"a.go":       "package sample\n\nfunc init() { _ = size() }\n",
		"c.go":       "package sample\n\nimport \"C\"\n\nfunc size() int { return int(C.sizeof_int) }\n",
		"c_nocgo.go": "//go:build !cgo\n\npackage sample\n\nfunc size() int { return 4 }\n",
	})
	if got := Lint(root, DefaultConfig()); len(got) != 0 {
		t.Errorf("import \"C\" のファイルは型の確かめから外れ、代わりのファイルだけで型が決まるはず: %v", got)
	}
}

func TestImportCFileStillGetsSyntaxOnlyRules(t *testing.T) {
	t.Parallel()
	root := writeFiles(t, map[string]string{
		"go.mod": "module sample\n\ngo 1.21\n",
		"c.go":   "package sample\n\nimport \"C\"\n\nfunc f() {\n\tgo func() {}()\n}\n",
	})
	if got := byRule(Lint(root, DefaultConfig()), "goroutine-placement"); len(got) == 0 {
		t.Errorf("import \"C\" のファイルにも構文だけの規則は当たるはず")
	}
}

func TestFilesForOtherCPUsAreTypedByAnotherTarget(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ file, body, rule string }{
		"linux/arm64 の型の誤り":     {"a_linux_arm64.go", "package sample\n\nvar n int = \"x\"\n", loadRule},
		"windows/arm64 の型の誤り":   {"a_windows_arm64.go", "package sample\n\nvar n int = \"x\"\n", loadRule},
		"darwin/amd64 の書き換わる変数": {"a_darwin_amd64.go", "package sample\n\nvar n int\n\nfunc bump() { n++ }\n\nfunc init() { bump() }\n", "no-mutable-globals"},
	} {
		name, c := name, c
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root := writeFiles(t, map[string]string{"go.mod": "module sample\n\ngo 1.21\n", c.file: c.body, "b.go": "package sample\n"})
			if got := byRule(Lint(root, DefaultConfig()), c.rule); len(got) == 0 {
				t.Errorf("%s が出るはず（どの組でも外れる OS と CPU のファイルを作らない）", c.rule)
			}
		})
	}
}

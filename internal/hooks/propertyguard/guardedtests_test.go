//declscope:core

package propertyguard

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	goTestPath = "internal/engine/step_property_test.go"
	goTestBase = "package engine\n\nimport (\n\t\"testing\"\n\n\t\"pgregory.net/rapid\"\n)\n\nvar draws = 100\n\n" +
		"func TestSteps(t *testing.T) {\n\trapid.Check(t, func(t *rapid.T) {\n\t\t_ = rapid.Int().Draw(t, \"n\")\n\t})\n}\n"
)

func seed(t *testing.T, root, rel, body string) {
	t.Helper()
	full := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestGoPropertyTestsAllowOnlyPlainAdditions(t *testing.T) {
	root := tree(t)
	seed(t, root, goTestPath, goTestBase)
	allowed := map[string]string{
		"新しいテストの追加":      goTestBase + "\nfunc TestMore(t *testing.T) {\n\tt.Log(draws)\n}\n",
		"新しい import と変数": strings.Replace(goTestBase, "import (", "import (\n\t\"strings\"", 1) + "\nvar more = strings.ToLower(\"A\")\n",
		"局所の := は許す":     goTestBase + "\nfunc helper() int {\n\tdraws := 1\n\treturn draws\n}\n",
	}
	denies := map[string]string{
		"既存の関数の本文を変える":   strings.Replace(goTestBase, "rapid.Int()", "rapid.Just(1)", 1),
		"既存の関数を消す":       "package engine\n\nvar draws = 100\n",
		"既存の変数を変える":      strings.Replace(goTestBase, "= 100", "= 1", 1),
		"読めない Go":        goTestBase + "func (",
		"新しいテストで t.Skip": goTestBase + "\nfunc TestMore(t *testing.T) {\n\tt.Skip(\"x\")\n}\n",
		"短縮の判定を足す":       goTestBase + "\nfunc TestMore(t *testing.T) {\n\tif testing.Short() {\n\t\treturn\n\t}\n}\n",
		"init を足す":       goTestBase + "\nfunc init() {\n}\n",
		"TestMain を足す":   goTestBase + "\nfunc TestMain(m *testing.M) {\n\tos.Exit(0)\n}\n",
		"flag で回数を変える":   goTestBase + "\nfunc TestMore(t *testing.T) {\n\t_ = flag.Set(\"rapid.checks\", \"1\")\n}\n",
		"既存の変数へ代入する":     goTestBase + "\nfunc TestMore(t *testing.T) {\n\tdraws = 1\n}\n",
		"ビルドの条件を付ける":     "//go:build ignore\n\n" + goTestBase,
	}
	for name, text := range allowed {
		if out := write(t, root, goTestPath, text); out != "" {
			t.Errorf("%s: 断った: %q", name, out)
		}
	}
	for name, text := range denies {
		if !denied(write(t, root, goTestPath, text)) {
			t.Errorf("%s: 断らない", name)
		}
	}
}

func TestGoPropertyTestEditsAreJudgedOnTheContentAfterApplyingTheEdit(t *testing.T) {
	root := tree(t)
	seed(t, root, goTestPath, goTestBase)
	edit := func(oldText, newText string) string {
		return decide(t, map[string]any{"tool_name": "Edit", "cwd": root, "tool_input": map[string]any{
			"file_path": goTestPath, "old_string": oldText, "new_string": newText}}, nil)
	}
	if !denied(edit("rapid.Check(t,", "rapid.Check(nil,")) {
		t.Error("rapid.Check の中身を変える編集を断らない")
	}
	if !denied(edit("\t_ = rapid.Int().Draw(t, \"n\")\n", "\t\tt.SkipNow()\n")) {
		t.Error("既存の関数の中へ SkipNow を入れる編集を断らない")
	}
	if out := edit("var draws = 100\n", "var draws = 100\nvar extra = 1\n"); out != "" {
		t.Errorf("変数の追加を断った: %q", out)
	}
}

func TestGoTestsNamedByTheLedgerOrByTheirNameAreGuarded(t *testing.T) {
	root := tree(t)
	listed := "internal/runner/loop_test.go"
	seed(t, root, listed, "package runner\n")
	seed(t, root, ledgerPath, strings.Replace(ledger, "tests/test_a_property.py::T::test_a", listed+"::TestLoop", 1))
	for _, rel := range []string{listed, "internal/x/replay_test.go", "internal/x/a_properties_test.go"} {
		seed(t, root, rel, "package x\n")
		if !denied(write(t, root, rel, "package x\n\nfunc TestA(t *testing.T) {\n\tt.Skip()\n}\n")) {
			t.Errorf("%s: 断らない", rel)
		}
	}
	seed(t, root, "internal/x/plain_test.go", "package x\n")
	if out := write(t, root, "internal/x/plain_test.go", "package x\n\nfunc TestA(t *testing.T) {\n\tt.Skip()\n}\n"); out != "" {
		t.Errorf("守りの外の _test.go を断った: %q", out)
	}
	if !denied(write(t, root, "internal/x/new_property_test.go", "package x\n\nfunc TestA(t *testing.T) {\n\tt.Skip()\n}\n")) {
		t.Error("新しい性質のテストでも skip は断る")
	}
	if out := write(t, root, "internal/x/new_property_test.go", "package x\n"); out != "" {
		t.Errorf("新しい性質のテストの作成を断った: %q", out)
	}
}

func TestPythonPropertyTestsAreNeverWeakenedBeforeTheSwitch(t *testing.T) {
	root := tree(t)
	py := "tests/test_a_property.py"
	for name, text := range map[string]string{"追記": "import unittest\nX = 1\n", "消す": "", "skip を足す": "import unittest\n@unittest.skip('x')\ndef t(): pass\n"} {
		if !denied(write(t, root, py, text)) {
			t.Errorf("既存の Python の性質のテストへの変更（%s）を断らない", name)
		}
	}
	if out := write(t, root, "tests/test_new_property.py", "import unittest\n\nclass T(unittest.TestCase):\n    def test_a(self):\n        pass\n"); out != "" {
		t.Errorf("新しい Python の性質のテストの作成を断った: %q", out)
	}
	for _, text := range []string{"@unittest.skip('x')\n", "unittest.expectedFailure\n", "setattr(a, 'b', 1)\n", "exec('x')\n"} {
		if !denied(write(t, root, "tests/test_new_property.py", text)) {
			t.Errorf("新しい Python の性質のテストの %q を断らない", text)
		}
	}
}

func TestGoToolsAreReadOnlyCommandsAndOtherWritesToGuardedGoTestsAreDenied(t *testing.T) {
	root := tree(t)
	for _, c := range []string{
		"go test -race ./internal/engine/ -run TestSteps -count=1 # " + goTestPath,
		"loopctl dev checkplan plan --table tools/check-plan.json",
		"loopctl dev ledger property verify --base origin/main tools/property-ledger/core.json",
		"cat " + goTestPath,
	} {
		if out := bash(t, root, c); out != "" {
			t.Errorf("%q: 断った: %q", c, out)
		}
	}
	for _, c := range []string{
		"sed -i 's/Check/Skip/' " + goTestPath,
		"echo x > " + goTestPath,
		"go test -c -o out.bin " + goTestPath,
		"go test -coverprofile=c.out " + goTestPath,
		"go test -o out.bin " + goTestPath,
		"go test -fuzz=FuzzX " + goTestPath,
		"loopctl dev checkplan quarantine add x tools/check-plan.json",
		"python3 -c \"open('" + goTestPath + "','w')\"",
	} {
		if !denied(bash(t, root, c)) {
			t.Errorf("%q: 断らない", c)
		}
	}
}

func TestThePropertyGuardNeverStartsAnotherProcess(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("ファイルを引けない: %v", err)
	}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		fset := token.NewFileSet()
		parsed, err := parser.ParseFile(fset, name, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, imp := range parsed.Imports {
			if imp.Path.Value == `"os/exec"` {
				t.Errorf("%s が os/exec を import している。性質の守りは外のプロセスを起こさない", name)
			}
		}
	}
}

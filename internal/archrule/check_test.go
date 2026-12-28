package archrule

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const checkedModule = "example.com/m"

func checkTable(t *testing.T) map[string][]string {
	t.Helper()
	table, err := layerTable(moduleRoot)
	if err != nil {
		t.Fatal(err)
	}
	return table
}

func TestTheLayerTableIsTheOneInGorules(t *testing.T) {
	want := map[string][]string{
		"domain":         {"domain"},
		"application":    {"domain", "application"},
		"infrastructure": {"domain", "application", "infrastructure"},
		"interface":      {"domain", "application", "infrastructure", "interface", ""},
	}
	if got := checkTable(t); !reflect.DeepEqual(got, want) {
		t.Fatalf("%s の AllowedImports が ARCHITECTURE.md 2.1 の表と違う: %v", LayerTableFile, got)
	}
}

func TestTheRepositoryKeepsTheLayerRules(t *testing.T) {
	module, err := modulePath(moduleRoot)
	if err != nil {
		t.Fatal(err)
	}
	got, err := check(moduleRoot, module, checkTable(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range got {
		t.Error(v)
	}
}

type checkCase struct {
	name string
	file string
	body string
}

func importToCheck(p string) string {
	return "import x \"" + p + "\"\n\nvar _ = x.Name\n"
}

var forbiddenCheckCases = []checkCase{
	{"domain から application", "internal/harness/domain/a.go", importToCheck(checkedModule + "/internal/harness/application")},
	{"domain から infrastructure", "internal/harness/domain/a.go", importToCheck(checkedModule + "/internal/harness/infrastructure")},
	{"domain から interface", "internal/harness/domain/a.go", importToCheck(checkedModule + "/internal/harness/interface")},
	{"domain から層の無いパッケージ", "internal/harness/domain/a.go", importToCheck(checkedModule + "/internal/pyjson")},
	{"application から infrastructure", "internal/harness/application/a.go", importToCheck(checkedModule + "/internal/harness/infrastructure")},
	{"application から interface", "internal/harness/application/a.go", importToCheck(checkedModule + "/internal/harness/interface")},
	{"application から層の無いパッケージ", "internal/harness/application/a.go", importToCheck(checkedModule + "/internal/pyjson")},
	{"infrastructure から interface", "internal/harness/infrastructure/a.go", importToCheck(checkedModule + "/internal/harness/interface")},
	{"infrastructure から層の無いパッケージ", "internal/harness/infrastructure/a.go", importToCheck(checkedModule + "/internal/pyjson")},
	{"ランナーの domain から interface", "internal/runner/domain/a.go", importToCheck(checkedModule + "/internal/runner/interface")},
	{"domain から時計", "internal/harness/domain/a.go", "import \"time\"\n\nvar _ = time.Second\n"},
	{"domain から os", "internal/harness/domain/a.go", "import \"os\"\n\nvar _ = os.Getenv\n"},
	{"domain から encoding/json", "internal/harness/domain/a.go", "import \"encoding/json\"\n\nvar _ = json.Marshal\n"},
	{"ランナーの domain から時計", "internal/runner/domain/a.go", "import \"time\"\n\nvar _ = time.Second\n"},
	{"application から時計", "internal/harness/application/a.go", "import \"time\"\n\nvar _ = time.Second\n"},
	{"application から引数の読み", "internal/harness/application/a.go", "import \"flag\"\n\nvar _ = flag.Parse\n"},
	{"application から os.Args", "internal/harness/application/a.go", "import \"os\"\n\nvar _ = os.Args\n"},
	{"application から標準出力", "internal/harness/application/a.go", "import \"os\"\n\nvar _ = os.Stdout\n"},
	{"application から標準入力", "internal/harness/application/a.go", "import \"os\"\n\nvar _ = os.Stdin\n"},
	{"application から標準エラー", "internal/harness/application/a.go", "import \"os\"\n\nvar _ = os.Stderr\n"},
	{"application から fmt.Println", "internal/harness/application/a.go", "import \"fmt\"\n\nfunc f() { fmt.Println(1) }\n"},
	{"application からプロセスの終了", "internal/harness/application/a.go", "import \"os\"\n\nfunc f() { os.Exit(1) }\n"},
	{"application から log", "internal/harness/application/a.go", "import \"log\"\n\nvar _ = log.Fatal\n"},
	{"application から一時ファイル", "internal/harness/application/a.go", "import \"os\"\n\nvar _ = os.CreateTemp\n"},
	{"application から一時フォルダ", "internal/harness/application/a.go", "import \"os\"\n\nvar _ = os.MkdirTemp\n"},
	{"application から ioutil", "internal/harness/application/a.go", "import \"io/ioutil\"\n\nvar _ = ioutil.TempFile\n"},
	{"application からアーカイブ", "internal/harness/application/a.go", "import \"archive/tar\"\n\nvar _ = tar.NewReader\n"},
	{"application から zip", "internal/harness/application/a.go", "import \"archive/zip\"\n\nvar _ = zip.NewReader\n"},
	{"application からプロセス", "internal/harness/application/a.go", "import \"os/exec\"\n\nvar _ = exec.Command\n"},
	{"application から os.StartProcess", "internal/harness/application/a.go", "import \"os\"\n\nvar _ = os.StartProcess\n"},
	{"application から syscall", "internal/harness/application/a.go", "import \"syscall\"\n\nvar _ = syscall.Exec\n"},
	{"application からソケット", "internal/harness/application/a.go", "import \"net\"\n\nvar _ = net.Dial\n"},
	{"application から net/http", "internal/harness/application/a.go", "import \"net/http\"\n\nvar _ = http.Get\n"},
	{"application から別名の os", "internal/harness/application/a.go", "import sys \"os\"\n\nvar _ = sys.Args\n"},
	{"application から . の os", "internal/harness/application/a.go", "import . \"os\"\n\nvar _ = Args\n"},
	{"ランナーの application から時計", "internal/runner/application/a.go", "import \"time\"\n\nvar _ = time.Second\n"},
	{"エンジンからランナー", "internal/harness/interface/a.go", importToCheck(checkedModule + "/internal/runner/application")},
	{"ランナーの application からエンジン", "internal/runner/application/a.go", importToCheck(checkedModule + "/internal/harness/domain")},
	{"ランナーの infrastructure からエンジンの application", "internal/runner/infrastructure/a.go", importToCheck(checkedModule + "/internal/harness/application")},
	{"記録からランナー", "internal/record/domain/a.go", importToCheck(checkedModule + "/internal/runner/domain")},
	{"記録から新しいエンジン", "internal/record/domain/a.go", importToCheck(checkedModule + "/internal/engine/domain/step")},
	{"記録の infrastructure から今のエンジン", "internal/record/infrastructure/a.go", importToCheck(checkedModule + "/internal/harness/domain")},
	{"新しいエンジンからランナー", "internal/engine/interface/a.go", importToCheck(checkedModule + "/internal/runner/application")},
	{"ランナーの infrastructure から改名前のエンジンのロック", "internal/runner/infrastructure/a.go", "import lock \"" + checkedModule + "/internal/harness/infrastructure\"\n\nvar _ = lock.Hold\n"},
	{"ランナーの interface から新しいエンジンの infrastructure", "internal/runner/interface/a.go", importToCheck(checkedModule + "/internal/engine/infrastructure/settings")},
	{"ランナーの infrastructure から新しいエンジンの application", "internal/runner/infrastructure/a.go", importToCheck(checkedModule + "/internal/engine/application/engine")},
	{"ランナーの application から新しいエンジンの domain", "internal/runner/application/a.go", importToCheck(checkedModule + "/internal/engine/domain/progress")},
}

var allowedCheckCases = []checkCase{
	{"domain から domain と許可の標準", "internal/harness/domain/a.go", "import (\n\t\"regexp\"\n\t\"strings\"\n\n\td \"" + checkedModule + "/internal/harness/domain/sub\"\n)\n\nvar _ = regexp.MustCompile\nvar _ = strings.Cut\nvar _ = d.Name\n"},
	{"application から domain と os.ReadFile", "internal/harness/application/a.go", "import (\n\t\"fmt\"\n\t\"os\"\n\n\td \"" + checkedModule + "/internal/harness/domain\"\n)\n\nvar _ = os.ReadFile\nvar _ = fmt.Sprintf\nvar _ = d.Name\n"},
	{"interface から層の無いパッケージ", "internal/harness/interface/a.go", importToCheck(checkedModule + "/internal/pyjson")},
	{"層の無い入口からどこでも", "cmd/loopctl/a.go", importToCheck(checkedModule + "/internal/harness/interface")},
	{"ランナーの application から新しいエンジンの application の口", "internal/runner/application/a.go", importToCheck(checkedModule + "/internal/engine/application/engine")},
	{"ランナーの domain からステップの表", "internal/runner/domain/a.go", importToCheck(checkedModule + "/internal/engine/domain/step")},
	{"新しいエンジンから記録", "internal/engine/domain/step/a.go", importToCheck(checkedModule + "/internal/record/domain")},
	{"ランナーから記録", "internal/runner/application/a.go", importToCheck(checkedModule + "/internal/record/domain")},
	{"テストのファイルは見ない", "internal/harness/domain/a_test.go", "import \"time\"\n\nvar _ = time.Now\n"},
}

func writeCheckedFile(t *testing.T, root, file, body string) {
	t.Helper()
	abs := filepath.Join(root, filepath.FromSlash(file))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatal(err)
	}
	pkg := filepath.Base(filepath.Dir(abs))
	if pkg == "interface" {
		pkg = "iface"
	}
	if err := os.WriteFile(abs, []byte("package "+pkg+"\n\n"+body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func checkedRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeCheckedFile(t, root, "internal/harness/infrastructure/loop_lock_file.go", "func Hold() {}\n")
	return root
}

func TestEachForbiddenLineStopsTheCheckAndRemovingItPasses(t *testing.T) {
	table := checkTable(t)
	for _, s := range forbiddenCheckCases {
		t.Run(s.name, func(t *testing.T) {
			root := checkedRoot(t)
			writeCheckedFile(t, root, s.file, s.body)
			got, err := check(root, checkedModule, table)
			if err != nil {
				t.Fatal(err)
			}
			if len(got) == 0 {
				t.Fatalf("%s の1行で検査が落ちない", s.file)
			}
			if !strings.HasPrefix(got[0].String(), s.file+":") {
				t.Errorf("違反の場所が %s を指さない: %s", s.file, got[0])
			}
			writeCheckedFile(t, root, s.file, "")
			after, err := check(root, checkedModule, table)
			if err != nil {
				t.Fatal(err)
			}
			for _, v := range after {
				t.Errorf("1行を消しても落ちる: %s", v)
			}
		})
	}
}

func TestAllowedReferencesPass(t *testing.T) {
	table := checkTable(t)
	for _, s := range allowedCheckCases {
		t.Run(s.name, func(t *testing.T) {
			root := checkedRoot(t)
			writeCheckedFile(t, root, s.file, s.body)
			got, err := check(root, checkedModule, table)
			if err != nil {
				t.Fatal(err)
			}
			for _, v := range got {
				t.Errorf("許される参照で落ちた: %s", v)
			}
		})
	}
}

func TestAnUnreadableFileFailsInsteadOfBeingSkipped(t *testing.T) {
	root := checkedRoot(t)
	writeCheckedFile(t, root, "internal/harness/domain/a.go", "func {\n")
	if _, err := check(root, checkedModule, checkTable(t)); err == nil {
		t.Fatal("読めないファイルを黙って飛ばした")
	}
}

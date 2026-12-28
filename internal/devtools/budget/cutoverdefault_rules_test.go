//declscope:core

package budget

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// WHY: 引数なしの検査が cutover の行の超過を保留すると、毎回の検査で Python の戻りを止められない
func TestPythonOverTheBudgetFailsWithoutAnyFlag(t *testing.T) {
	root := t.TempDir()
	table := `{"version":1,"about":"a","items":[{"id":"python_files","label":"Python のファイル","limit":0,"count":"files","glob":"**/*.py","from":"cutover"}]}`
	for rel, body := range map[string]string{tableRel: table, "skills/example.py": "print(1)\n"} {
		full := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "-A"}} {
		if out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	var out, errs bytes.Buffer
	if code := Main([]string{"--root", root}, &out, &errs); code != exitOver {
		t.Fatalf("Python のファイルがあるのに終了コード %d\n%s%s", code, out.String(), errs.String())
	}
}

//declscope:core

package ledger

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// WHY: 一時のフォルダを作れないまま進むと、変異が作業ディレクトリへ書かれ、本物のファイルを壊す
func TestMutantsWriteNothingIntoTheWorkingDirectoryWhenNoTempFolderCanBeMade(t *testing.T) {
	files := demoFiles()
	files["tools/property-ledger/mutants/m.json"] = `{"mutants":[{"id":"P-DEMO-01","file":"demo/demo.go","find":"n / 2","replace":"n / 3"}]}`
	root := newRepo(t, files)
	work := t.TempDir()
	before, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(work); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(before) }) // WHY: 戻れなくても試験は終わっていて、判定には響かない
	t.Setenv("TMPDIR", filepath.Join(work, "missing", "tmp"))
	failing := func(string, []byte, ...string) (int, string) { return 1, "--- FAIL: TestHalf" }
	problems := RunAll(&strings.Builder{}, failing, root, "", nil)
	entries, err := os.ReadDir(work)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Fatalf("作業ディレクトリに書いた: %v", names)
	}
	if len(problems) != 1 || !strings.Contains(problems[0], "一時のフォルダ") {
		t.Fatalf("一時のフォルダを作れないことを不合格として出さない: %v", problems)
	}
}

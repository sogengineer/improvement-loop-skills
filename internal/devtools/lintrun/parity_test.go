//declscope:core

package lintrun

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

const repoRoot = "../../.."

func TestSamplesMatchTheGolden(t *testing.T) {
	root, err := filepath.Abs(repoRoot)
	if err != nil {
		t.Fatal(err)
	}
	for tool, binary := range map[string]string{"declscope": "declscope", "golangci": "golangci-lint"} {
		if _, err := os.Stat(filepath.Join(root, "tools", ".bin", binary)); err != nil {
			t.Logf("%s の実行ファイルが tools/.bin に無いので飛ばす", tool)
			continue
		}
		want, err := os.ReadFile(filepath.Join("testdata", "samples-"+tool+".txt"))
		if err != nil {
			t.Fatal(err)
		}
		var out, errs bytes.Buffer
		code := Main([]string{tool, "samples", "--root", root}, &out, &errs)
		if out.String()+errs.String() != string(want) || code != 0 {
			t.Fatalf("%s: 見本と違う（終了コード %d）\n--- 見本\n%s\n--- Go\n%s%s", tool, code, want, out.String(), errs.String())
		}
	}
}

func TestMainRejectsUnknownToolsAndActions(t *testing.T) {
	for _, args := range [][]string{nil, {"golangci"}, {"other", "run"}, {"golangci", "fix"}} {
		var out, errs bytes.Buffer
		if code := Main(args, &out, &errs); code != exitUsage || errs.Len() == 0 {
			t.Fatalf("%v: %d %q", args, code, errs.String())
		}
	}
}

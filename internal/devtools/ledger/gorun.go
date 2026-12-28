//declscope:core

// WHY: 組み立ての失敗や panic まで「落ちた」と数えると、守りが見つけていない変異が合格になる
package ledger

import (
	"fmt"
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"strings"
)

type goRunner struct{}

var goForbidden = regexp.MustCompile(`\bpanic\(|\bt\.(?:Fatal|Fatalf|Error|Errorf|FailNow|Fail)\b|\bos\.Exit\b|\blog\.Fatal`)

func (goRunner) handles(path string) bool { return strings.HasSuffix(path, ".go") }

func (goRunner) copied(string) []string {
	return []string{"go.mod", "go.sum", "cmd", "internal", "tools"}
}

func (goRunner) forbidden() (*regexp.Regexp, string) {
	return goForbidden, "panic・t.Fatal・os.Exit など落とす文"
}

func (goRunner) compile(path string) (string, error) {
	if _, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution); err != nil {
		return "文法", fmt.Errorf("go の構文を読めない: %w", err)
	}
	return "文法", nil
}

func (goRunner) run(run Exec, copyDir string, test, _ string, _ string) (int, string) {
	ref := parseRef(test)
	pkg := "./" + filepath.ToSlash(filepath.Dir(ref.path))
	return run(copyDir, nil, "go", "test", "-count=1", "-run", "^"+ref.name+"$", pkg)
}

func (goRunner) killed(code int, output string) bool {
	return code != 0 && strings.Contains(output, "--- FAIL:") && !strings.Contains(output, "[build failed]") && !strings.Contains(output, "panic:")
}

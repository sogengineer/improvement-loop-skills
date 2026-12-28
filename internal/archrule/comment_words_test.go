package archrule

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var commentWordsOld = regexp.MustCompile(`核|段|担当|札|関門|第二意見|区切り|模型`)

var commentWordsDirs = []string{"internal/hooks", "internal/runner", "cmd"}

func TestGoCommentsUseOnlyTheGlossaryWords(t *testing.T) {
	for _, dir := range commentWordsDirs {
		err := filepath.WalkDir(filepath.Join(moduleRoot, dir), func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			fset := token.NewFileSet()
			file, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
			if err != nil {
				return err
			}
			for _, group := range file.Comments {
				for _, c := range group.List {
					if word := commentWordsOld.FindString(strings.ReplaceAll(c.Text, "段階", "")); word != "" {
						t.Errorf("%s: コメントに使わない語 %q がある（GLOSSARY.md の語にする）: %s", fset.Position(c.Pos()), word, c.Text)
					}
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

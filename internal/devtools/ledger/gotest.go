//declscope:core

package ledger

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"sort"
	"strconv"
	"strings"
)

type goLang struct{}

func languages() []testLang { return []testLang{goLang{}} }

func (goLang) handles(path string) bool { return strings.HasSuffix(path, "_test.go") }

func parseGo(source string) (*ast.File, error) {
	f, err := parser.ParseFile(token.NewFileSet(), "x_test.go", source, parser.SkipObjectResolution)
	if err != nil {
		return nil, fmt.Errorf("go の構文を読めない: %w", err)
	}
	return f, nil
}

func topFuncs(f *ast.File) map[string]*ast.FuncDecl {
	out := map[string]*ast.FuncDecl{}
	for _, d := range f.Decls {
		if fn, ok := d.(*ast.FuncDecl); ok && fn.Recv == nil {
			out[fn.Name.Name] = fn
		}
	}
	return out
}

func skipCalls(fn *ast.FuncDecl) []string {
	found := map[string]bool{}
	if fn == nil || fn.Body == nil {
		return nil
	}
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok && strings.HasPrefix(sel.Sel.Name, "Skip") {
			found[sel.Sel.Name] = true
		}
		return true
	})
	out := make([]string, 0, len(found))
	for k := range found {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func mentionsID(fn *ast.FuncDecl, id string) bool {
	found := false
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING {
			if s, err := strconv.Unquote(lit.Value); err == nil && s == id {
				found = true
			}
		}
		return !found
	})
	return found
}

func isTestSignature(fn *ast.FuncDecl) bool {
	if !strings.HasPrefix(fn.Name.Name, "Test") || fn.Type.Params == nil || len(fn.Type.Params.List) != 1 {
		return false
	}
	star, ok := fn.Type.Params.List[0].Type.(*ast.StarExpr)
	if !ok {
		return false
	}
	sel, ok := star.X.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == "T"
}

func (goLang) check(label string, ref testRef, source string) ([]string, bool) {
	f, err := parseGo(source)
	if err != nil {
		return []string{fmt.Sprintf("G3 %s: %s が読めない（%s）", label, ref.path, err)}, false
	}
	funcs := topFuncs(f)
	fn := funcs[ref.name]
	if fn == nil {
		return []string{fmt.Sprintf("G3 %s: %s に %s が無い", label, ref.path, ref.name)}, true
	}
	var out []string
	if !isTestSignature(fn) {
		out = append(out, fmt.Sprintf("G3 %s: %s が TestXxx(t *testing.T) の形でなく、go test に拾われない", label, ref.name))
	}
	if found := append(skipCalls(fn), skipCalls(funcs["TestMain"])...); len(found) > 0 {
		sort.Strings(found)
		out = append(out, skipMessage(label, found))
	}
	if fn.Body == nil || !mentionsID(fn, label) {
		out = append(out, fmt.Sprintf("G3 %s: %s が記号 %s の文字列を使っていない（性質を記号で名指す）", label, ref.name, label))
	}
	return out, true
}

func declCounts(f *ast.File) map[string]int {
	counts := map[string]int{}
	for _, d := range f.Decls {
		switch x := d.(type) {
		case *ast.FuncDecl:
			name := x.Name.Name
			if x.Recv != nil && len(x.Recv.List) > 0 {
				name = types(x.Recv.List[0].Type) + "." + name
			}
			counts[name]++
		case *ast.GenDecl:
			for _, spec := range x.Specs {
				switch s := spec.(type) {
				case *ast.TypeSpec:
					counts[s.Name.Name]++
				case *ast.ValueSpec:
					for _, n := range s.Names {
						counts[n.Name]++
					}
				}
			}
		}
	}
	delete(counts, "_")
	delete(counts, "init")
	return counts
}

func types(e ast.Expr) string {
	switch x := e.(type) {
	case *ast.StarExpr:
		return types(x.X)
	case *ast.Ident:
		return x.Name
	}
	return "?"
}

func (goLang) rebinding(oldSource, newSource string) []string {
	oldFile, err1 := parseGo(oldSource)
	newFile, err2 := parseGo(newSource)
	if err1 != nil || err2 != nil {
		return nil
	}
	before, after := declCounts(oldFile), declCounts(newFile)
	names := make([]string, 0, len(before))
	for n := range before {
		names = append(names, n)
	}
	sort.Strings(names)
	var out []string
	for _, n := range names {
		if before[n] != after[n] {
			out = append(out, fmt.Sprintf("base にある名前 %s の再代入・再定義・削除（%d 回が %d 回）", n, before[n], after[n]))
		}
	}
	return out
}

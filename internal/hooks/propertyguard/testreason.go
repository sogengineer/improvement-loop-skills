//declscope:core

package propertyguard

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"regexp"
	"strings"
)

var (
	// WHY: 構文木を読まないので、変数の名に出ただけでも断る。形を絞るとテストを弱める書き方を見逃す
	pyWeaken = regexp.MustCompile(`(?i)\b(?:skip|skipif|skiptest|skipunless|expectedfailure|xfail|setupmodule|setupclass|globals|setattr|delattr|vars|exec|eval|locals)\b`)
	// WHY: rapid の回数は flag で変えられるので、flag パッケージはどの呼び出しも弱める形として断る
	goWeaken = setOf("skip", "skipf", "skipnow", "short", "exit", "goexit")
	goPath   = regexp.MustCompile(`(?i)_test\.go$`)
)

func testReason(path, oldText string, hasOld bool, text string) string {
	if goPath.MatchString(path) {
		return goTestReason(oldText, hasOld, text)
	}
	if hasOld {
		return "切り替えまでの Python の性質のテストは、既存のファイルの変更を確かめられないので断る（新しいファイルの作成だけ許す）"
	}
	if found := pyWeaken.FindString(text); found != "" {
		return fmt.Sprintf("新しいテストに skip・expectedFailure・動的な書き換え（%s）が含まれる。テストを飛ばす形の追加は断る", found)
	}
	return ""
}

type decl struct {
	name, src string
	node      ast.Node
}

func declsOf(fset *token.FileSet, f *ast.File) []decl {
	var out []decl
	add := func(name string, n ast.Node) {
		var b bytes.Buffer
		_ = format.Node(&b, fset, n) // WHY: 構文木を書き戻せなければ空の字になり、変更の比べで食い違いとして断る側に倒れる
		out = append(out, decl{name: name, src: b.String(), node: n})
	}
	for _, d := range f.Decls {
		gen, isGen := d.(*ast.GenDecl)
		if fn, isFn := d.(*ast.FuncDecl); isFn {
			add(fn.Name.Name, fn)
		}
		if !isGen {
			continue
		}
		for _, spec := range gen.Specs {
			switch s := spec.(type) {
			case *ast.TypeSpec:
				add(s.Name.Name, s)
			case *ast.ValueSpec:
				add(s.Names[0].Name, s)
			case *ast.ImportSpec:
				add(s.Path.Value, s)
			}
		}
	}
	return out
}

func buildLines(f *ast.File) string {
	var lines []string
	for _, group := range f.Comments {
		for _, c := range group.List {
			if strings.HasPrefix(c.Text, "//go:") || strings.HasPrefix(c.Text, "// +build") {
				lines = append(lines, c.Text)
			}
		}
	}
	return strings.Join(lines, "\n")
}

func goTestReason(oldText string, hasOld bool, text string) string {
	fset := token.NewFileSet()
	next, err := parser.ParseFile(fset, "new.go", text, parser.ParseComments)
	if err != nil {
		return "Go として読めなくなる変更は断る"
	}
	prev := &ast.File{}
	if hasOld {
		if prev, err = parser.ParseFile(fset, "old.go", oldText, parser.ParseComments); err != nil {
			return "今のテストが読めないので断る"
		}
	}
	if buildLines(prev) != buildLines(next) {
		return "ビルドの条件・コンパイラへの指示（//go:）の変更は断る（テストが組み込まれなくなる）"
	}
	was, top := map[string]int{}, map[string]bool{}
	for _, d := range declsOf(fset, prev) {
		was[d.name+"\x00"+d.src]++
		top[d.name] = true
	}
	var added []decl
	for _, d := range declsOf(fset, next) {
		if key := d.name + "\x00" + d.src; was[key] > 0 {
			was[key]--
		} else {
			added = append(added, d)
		}
	}
	for key, left := range was {
		if left > 0 {
			return fmt.Sprintf("既存の定義 %s の変更・削除・改名は断る（新しい定義の追加だけ許す）", strings.SplitN(key, "\x00", 2)[0])
		}
	}
	for _, d := range added {
		if found := weakening(d, top); found != "" {
			return found
		}
	}
	return ""
}

func weakening(d decl, top map[string]bool) string {
	reason := ""
	ast.Inspect(d.node, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FuncDecl:
			if x.Recv == nil && (x.Name.Name == "init" || x.Name.Name == "TestMain") {
				reason = "init・TestMain の追加は断る（全部の試験の前後を握れる）"
			}
		case *ast.SelectorExpr:
			if goWeaken[strings.ToLower(x.Sel.Name)] || isIdent(x.X, "flag") {
				reason = fmt.Sprintf("追加に skip・short・flag・exit など、テストを飛ばす・弱める名前（%s）が含まれる", x.Sel.Name)
			}
		case *ast.AssignStmt:
			for _, left := range x.Lhs {
				if id, ok := left.(*ast.Ident); ok && top[id.Name] && x.Tok != token.DEFINE {
					reason = fmt.Sprintf("既存の最上位の名前 %s への代入は断る", id.Name)
				}
			}
		}
		return reason == ""
	})
	return reason
}

func isIdent(n ast.Expr, name string) bool {
	id, ok := n.(*ast.Ident)
	return ok && id.Name == name
}

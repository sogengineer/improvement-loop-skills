package main

import (
	"go/ast"
	"go/token"
	"go/types"
)

var genericFuncNames = []string{"Process", "Handle", "Do", "Get", "Fetch", "Execute"}

var genericVarNames = []string{"data", "result", "info", "item", "tmp", "temp"}

//declscope:shared
func checkGenericNames(p *Program, _ Config) []Violation {
	var out []Violation
	for _, u := range p.units() {
		ifaces := u.interfaces()
		for _, f := range u.files {
			if f.Test || !inLayers(f, "domain", "application") {
				continue
			}
			out = append(out, p.genericNamesIn(f, ifaces)...)
		}
	}
	return out
}

func (p *Program) genericNamesIn(f *SourceFile, ifaces []*types.Interface) []Violation {
	var out []Violation
	flagVar := func(id *ast.Ident) {
		if inSet(genericVarNames, id.Name) {
			out = append(out, p.report(f, id.Pos(), "generic-names", "変数の名 "+id.Name+" が汎用の語だけ"))
		}
	}
	ast.Inspect(f.AST, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FuncDecl:
			if !inSet(genericFuncNames, x.Name.Name) {
				return true
			}
			if x.Recv != nil && len(x.Recv.List) > 0 && satisfiesInterfaceMethod(ifaces, f.Info.TypeOf(x.Recv.List[0].Type), x.Name.Name) {
				return true
			}
			out = append(out, p.report(f, x.Pos(), "generic-names", "関数の名 "+x.Name.Name+" が技術の動詞だけ"))
		case *ast.AssignStmt:
			if x.Tok == token.DEFINE {
				for _, lhs := range x.Lhs {
					if id, ok := lhs.(*ast.Ident); ok {
						flagVar(id)
					}
				}
			}
		case *ast.ValueSpec:
			for _, id := range x.Names {
				flagVar(id)
			}
		case *ast.RangeStmt:
			if x.Tok == token.DEFINE {
				for _, e := range []ast.Expr{x.Key, x.Value} {
					if id, ok := e.(*ast.Ident); ok {
						flagVar(id)
					}
				}
			}
		}
		return true
	})
	return out
}

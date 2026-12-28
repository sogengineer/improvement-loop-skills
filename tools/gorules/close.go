package main

import (
	"go/ast"
	"go/types"
)

var openFuncsToClose = []string{"Open", "Create", "OpenFile", "CreateTemp"}

//declscope:shared
func checkCloseDeferred(p *Program, _ Config) []Violation {
	var out []Violation
	for _, f := range p.Files {
		if f.Test || f.Info == nil {
			continue
		}
		info := f.Info
		eachFunc(f.AST, func(_ *ast.FuncType, body *ast.BlockStmt, _ *ast.FuncDecl) {
			if body == nil {
				return
			}
			handled := map[types.Object]bool{}
			ast.Inspect(body, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.SelectorExpr:
					if id, ok := x.X.(*ast.Ident); ok && x.Sel.Name == "Close" {
						handled[info.Uses[id]] = true
					}
				case *ast.ReturnStmt:
					for _, r := range x.Results {
						if id, ok := unparen(r).(*ast.Ident); ok {
							handled[info.Uses[id]] = true
						}
					}
				}
				return true
			})
			walkOwn(body, func(n ast.Node) bool {
				as, ok := n.(*ast.AssignStmt)
				if !ok || len(as.Rhs) != 1 || len(as.Lhs) == 0 {
					return true
				}
				call, ok := unparen(as.Rhs[0]).(*ast.CallExpr)
				id, isIdent := as.Lhs[0].(*ast.Ident)
				if !ok || !isIdent || id.Name == "_" || !isPkgFunc(calledFunc(info, call), "os", openFuncsToClose...) {
					return true
				}
				obj := info.Defs[id]
				if obj == nil {
					obj = info.Uses[id]
				}
				if !handled[obj] {
					out = append(out, p.report(f, as.Pos(), "close-deferred", "開いた "+id.Name+" を閉じていない"))
				}
				return true
			})
		})
	}
	return out
}

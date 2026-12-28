package main

import (
	"go/ast"
	"go/token"
	"go/types"
)

func isGlobalVar(v *types.Var) bool {
	return !v.IsField() && v.Pkg() != nil && v.Parent() == v.Pkg().Scope()
}

func globalVarOf(info *types.Info, e ast.Expr) *types.Var {
	for {
		switch x := unparen(e).(type) {
		case *ast.Ident:
			v, _ := info.Uses[x].(*types.Var)
			if v != nil && isGlobalVar(v) {
				return v
			}
			return nil
		case *ast.SelectorExpr:
			v, ok := info.Uses[x.Sel].(*types.Var)
			if ok && !v.IsField() {
				return globalOrNil(v)
			}
			e = x.X
		case *ast.IndexExpr:
			e = x.X
		case *ast.StarExpr:
			e = x.X
		default:
			return nil
		}
	}
}

func globalOrNil(v *types.Var) *types.Var {
	if isGlobalVar(v) {
		return v
	}
	return nil
}

//declscope:shared
func checkNoMutableGlobals(p *Program, _ Config) []Violation {
	var out []Violation
	for _, f := range p.Files {
		if f.Test || f.Info == nil {
			continue
		}
		note := func(e ast.Expr) {
			if v := globalVarOf(f.Info, e); v != nil {
				out = append(out, p.report(f, e.Pos(), "no-mutable-globals", "パッケージの変数 "+v.Name()+" を関数の中で書き換えている"))
			}
		}
		ast.Inspect(f.AST, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.AssignStmt:
				for _, lhs := range x.Lhs {
					note(lhs)
				}
			case *ast.IncDecStmt:
				note(x.X)
			case *ast.UnaryExpr:
				if x.Op == token.AND {
					if v := globalVarOf(f.Info, x.X); v != nil {
						out = append(out, p.report(f, x.Pos(), "no-mutable-globals", "パッケージの変数 "+v.Name()+" の番地を取ると、外から書き換えられる（値で返すか、添字で返す）"))
					}
				}
			}
			return true
		})
	}
	return out
}

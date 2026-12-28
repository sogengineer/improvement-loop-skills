package main

import (
	"go/ast"
	"go/types"
)

// WHY: 場所を返す関数の誤りを理由つきで捨てると、空の名が場所になり作業ディレクトリを読み書きする
var locationFuncs = map[string][]string{
	"os":            {"MkdirTemp", "CreateTemp", "Getwd", "UserHomeDir", "UserCacheDir", "UserConfigDir", "Executable", "Readlink"},
	"path/filepath": {"Abs", "EvalSymlinks"},
	"io/ioutil":     {"TempDir", "TempFile"},
}

func locationCall(info *types.Info, rhs []ast.Expr) (string, bool) {
	if len(rhs) != 1 {
		return "", false
	}
	call, ok := unparen(rhs[0]).(*ast.CallExpr)
	if !ok {
		return "", false
	}
	// WHY: 名だけで照らすと、場所を扱わない同じ名の関数（自前の Abs など）まで止まる
	fn := calledFunc(info, call)
	for pkg, names := range locationFuncs {
		if isPkgFunc(fn, pkg, names...) {
			return fn.Name(), true
		}
	}
	return "", false
}

//declscope:shared
func checkLocationErrorDiscard(p *Program, _ Config) []Violation {
	var out []Violation
	for _, f := range p.Files {
		if f.Info == nil {
			continue
		}
		info := f.Info
		ast.Inspect(f.AST, func(n ast.Node) bool {
			var lhs, rhs []ast.Expr
			switch x := n.(type) {
			case *ast.AssignStmt:
				lhs, rhs = x.Lhs, x.Rhs
			case *ast.ValueSpec:
				for _, name := range x.Names {
					lhs = append(lhs, name)
				}
				rhs = x.Values
			default:
				return true
			}
			if name, ok := locationCall(info, rhs); ok && discardsError(info, lhs, rhs) {
				out = append(out, p.report(f, n.Pos(), "location-error-discard", name+" の誤りを _ で捨てている"))
			}
			return true
		})
	}
	return out
}

package main

import (
	"go/ast"
	"go/types"
)

// WHY: 孫が出力の管を受け継ぐので、子だけを止めると孫が終わるまで戻らない
//
//declscope:shared
func checkExecWaitDelay(p *Program, _ Config) []Violation {
	var out []Violation
	for _, f := range p.Files {
		if f.Test || f.Info == nil {
			continue
		}
		for _, decl := range f.AST.Decls {
			assigned, delayed := execWaitDelayNames(f.Info, decl)
			ast.Inspect(decl, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok || !isPkgFunc(calledFunc(f.Info, call), "os/exec", "CommandContext") {
					return true
				}
				switch name, ok := assigned[call]; {
				case !ok || !delayed[name]:
					out = append(out, p.report(f, call.Pos(), "exec-wait-delay", "exec.CommandContext で作ったコマンドに、同じ宣言の中で WaitDelay を置いていない"))
				case !execWaitDelayRead(f.Info, f.AST):
					out = append(out, p.report(f, call.Pos(), "exec-wait-delay", "WaitDelay を置いたコマンドの終わりで、同じファイルの中で exec.ErrWaitDelay を読み替えていない（終了コード0の子を失敗に数える）"))
				}
				return true
			})
		}
	}
	return out
}

// WHY: WaitDelay がどこかにあるかだけを見ると、別のコマンドに置いた形が通る
func execWaitDelayNames(info *types.Info, decl ast.Decl) (map[*ast.CallExpr]string, map[string]bool) {
	assigned, delayed := map[*ast.CallExpr]string{}, map[string]bool{}
	pair := func(lhs, rhs ast.Expr) {
		if call, ok := unparen(rhs).(*ast.CallExpr); ok && isPkgFunc(calledFunc(info, call), "os/exec", "CommandContext") {
			assigned[call] = types.ExprString(lhs)
		}
		if sel, ok := lhs.(*ast.SelectorExpr); ok && sel.Sel.Name == "WaitDelay" {
			delayed[types.ExprString(sel.X)] = true
		}
	}
	ast.Inspect(decl, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.AssignStmt:
			for i := range x.Lhs {
				if len(x.Lhs) == len(x.Rhs) {
					pair(x.Lhs[i], x.Rhs[i])
				}
			}
		case *ast.ValueSpec:
			for i := range x.Names {
				if len(x.Names) == len(x.Values) {
					pair(x.Names[i], x.Values[i])
				}
			}
		}
		return true
	})
	return assigned, delayed
}

// WHY: WaitDelay を置くと、孫が出力の管を握れば終了コード0の子でも exec.ErrWaitDelay が返る
func execWaitDelayRead(info *types.Info, file *ast.File) bool {
	found := false
	ast.Inspect(file, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok && isPkgObject(info.Uses[sel.Sel], "os/exec", "ErrWaitDelay") {
			found = true
		}
		return !found
	})
	return found
}

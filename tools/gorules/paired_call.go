package main

import (
	"fmt"
	"go/ast"
)

//declscope:shared
func checkPairedCall(p *Program, cfg Config) []Violation {
	var out []Violation
	for _, pair := range cfg.CallPairs {
		ports, missing := p.resolvePortSet([]string{pair.Port}, "paired-call", "CallPairs")
		out = append(out, missing...)
		for _, f := range p.Files {
			if f.Test || f.Info == nil {
				continue
			}
			eachFunc(f.AST, func(_ *ast.FuncType, body *ast.BlockStmt, _ *ast.FuncDecl) {
				if body == nil {
					return
				}
				var begins []*ast.CallExpr
				ended := false
				match := func(call *ast.CallExpr, name string) bool {
					fn := calledFunc(f.Info, call)
					sel, isSel := unparen(call.Fun).(*ast.SelectorExpr)
					if fn == nil || !isSel || fn.Name() != name {
						return false
					}
					s := f.Info.Selections[sel]
					return s != nil && ports.owns(s.Recv(), fn)
				}
				walkOwn(body, func(n ast.Node) bool {
					switch x := n.(type) {
					case *ast.CallExpr:
						if match(x, pair.Begin) {
							begins = append(begins, x)
						}
					case *ast.DeferStmt:
						ast.Inspect(x, func(y ast.Node) bool {
							if call, ok := y.(*ast.CallExpr); ok && match(call, pair.End) {
								ended = true
							}
							return true
						})
					}
					return true
				})
				if !ended {
					for _, call := range begins {
						out = append(out, p.report(f, call.Pos(), "paired-call",
							fmt.Sprintf("%s を呼んだ関数の中に defer の %s が無い", pair.Begin, pair.End)))
					}
				}
			})
		}
	}
	return out
}

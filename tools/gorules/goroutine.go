package main

import (
	"fmt"
	"go/ast"
	"go/types"
	"strconv"
)

// WHY: 選択式の字で照らすと `import . "sync"` の形がすり抜けるので、名前の解決（Uses）で当てる
//
//declscope:shared
func checkGoroutinePlacement(p *Program, cfg Config) []Violation {
	var out []Violation
	for _, f := range p.Files {
		if f.Module == nil {
			continue
		}
		ast.Inspect(f.AST, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.GoStmt:
				out = append(out, p.report(f, x.Pos(), "goroutine-placement", "素の go 文を書いている（errgroup の Go か TryGo から起こす）"))
			case *ast.Ident:
				if f.Info == nil {
					return true
				}
				obj := f.Info.Uses[x]
				if _, isType := obj.(*types.TypeName); isType && isPkgObject(obj, "sync", "WaitGroup") {
					out = append(out, p.report(f, x.Pos(), "goroutine-placement", "sync.WaitGroup を使っている（errgroup の Wait で待つ）"))
				}
				if isPkgObject(obj, "time", "AfterFunc") || isPkgObject(obj, "context", "AfterFunc") {
					out = append(out, p.report(f, x.Pos(), "goroutine-placement", obj.Pkg().Name()+".AfterFunc で goroutine を起こしている（errgroup の Go から起こす）"))
				}
			case *ast.ImportSpec:
				if path, err := strconv.Unquote(x.Path.Value); err == nil && path == errgroupPath && !inSet(cfg.GoroutineLayers, f.Layer) {
					out = append(out, p.report(f, x.Pos(), "goroutine-placement",
						fmt.Sprintf("%s の層で errgroup を import している", layerName(f.Layer))))
				}
			}
			return true
		})
	}
	return out
}

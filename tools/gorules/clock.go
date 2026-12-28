package main

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"strings"
)

var wallClockFuncs = map[string]bool{
	"Now": true, "Since": true, "Until": true, "After": true, "Tick": true, "NewTimer": true, "NewTicker": true,
}

func inClockPackage(f *SourceFile, cfg Config) bool {
	for _, dir := range cfg.ClockPackages {
		if f.Dir == dir || strings.HasSuffix(f.Dir, "/"+dir) {
			return true
		}
	}
	return false
}

func clockObjName(obj types.Object) (string, bool) {
	if obj == nil || obj.Pkg() == nil || obj.Pkg().Path() != "time" {
		return "", false
	}
	if fn, ok := obj.(*types.Func); ok && fn.Type().(*types.Signature).Recv() != nil {
		return "Time." + fn.Name(), true
	}
	if v, ok := obj.(*types.Var); ok && v.IsField() {
		return "", false
	}
	return obj.Name(), true
}

// WHY: テストが実時間の長さで合否を決めると重い機械でだけ落ちる。眠るのは出来事を待つ for の1歩だけ（テストは forbidigo の外）
func clockSleepViolations(f *SourceFile) []ast.Node {
	var out []ast.Node
	var stack []ast.Node
	ast.Inspect(f.AST, func(n ast.Node) bool {
		if n == nil {
			stack = stack[:len(stack)-1]
			return true
		}
		if id, ok := n.(*ast.Ident); ok {
			if name, isClock := clockObjName(f.Info.Uses[id]); isClock && name == "Sleep" && !clockSleepPolls(id, stack) {
				out = append(out, id)
			}
		}
		stack = append(stack, n)
		return true
	})
	return out
}

func clockSleepPolls(id *ast.Ident, stack []ast.Node) bool {
	i := len(stack) - 1
	var callee ast.Node = id
	if sel, ok := stack[i].(*ast.SelectorExpr); ok && sel.Sel == id {
		callee, i = sel, i-1
	}
	if call, ok := stack[i].(*ast.CallExpr); !ok || call.Fun != callee {
		return false
	}
	for ; i >= 0; i-- {
		switch loop := stack[i].(type) {
		case *ast.FuncLit, *ast.FuncDecl:
			return false
		case *ast.ForStmt:
			if loop.Cond != nil || clockSleepLoopExits(loop.Body) {
				return true
			}
		}
	}
	return false
}

func clockSleepLoopExits(body *ast.BlockStmt) bool {
	exits := false
	ast.Inspect(body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.ReturnStmt:
			exits = true
		case *ast.BranchStmt:
			exits = exits || x.Tok == token.BREAK || x.Tok == token.GOTO
		}
		return !exits
	})
	return exits
}

//declscope:shared
func checkClock(p *Program, cfg Config) []Violation {
	var out []Violation
	for _, f := range p.Files {
		if f.Info == nil {
			continue
		}
		info := f.Info
		clock := inClockPackage(f, cfg)
		if !clock {
			for _, n := range clockSleepViolations(f) {
				out = append(out, p.report(f, n.Pos(), "clock", "時計の口の外で time.Sleep で眠っている（実時間で待つのは、出来事を確かめる for の回りの1歩だけ）"))
			}
		}
		pinned := map[ast.Expr]bool{}
		ast.Inspect(f.AST, func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok && (sel.Sel.Name == "UTC" || sel.Sel.Name == "In") {
				pinned[unparen(sel.X)] = true
			}
			return true
		})
		ast.Inspect(f.AST, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.Ident:
				name, ok := clockObjName(info.Uses[x])
				switch {
				case !ok:
				case wallClockFuncs[name] && !clock:
					out = append(out, p.report(f, x.Pos(), "clock", "時計の口の外で time."+name+" を読んでいる"))
				case name == "Local" || name == "Time.Local":
					out = append(out, p.report(f, x.Pos(), "clock", "time.Local（地域の時刻）を使っている"))
				}
			case *ast.CallExpr:
				fn := calledFunc(info, x)
				if isPkgFunc(fn, "time", "Unix", "UnixMilli", "UnixMicro") && fn.Type().(*types.Signature).Recv() == nil && !pinned[x] {
					out = append(out, p.report(f, x.Pos(), "clock", "time."+fn.Name()+" は地域の時刻を返す（.UTC() か .In(<場所>) を続ける）"))
				}
				if isPkgFunc(fn, "time", "LoadLocation") && len(x.Args) == 1 {
					if tv, ok := info.Types[x.Args[0]]; ok && tv.Value != nil && tv.Value.Kind() == constant.String &&
						constant.StringVal(tv.Value) == "Local" {
						out = append(out, p.report(f, x.Pos(), "clock", "time.LoadLocation(\"Local\") で地域の時刻を使っている"))
					}
				}
			}
			return true
		})
	}
	return out
}

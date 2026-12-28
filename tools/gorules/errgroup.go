package main

import (
	"go/ast"
	"go/constant"
	"go/types"
)

func isErrgroupGroup(t types.Type) bool {
	named := namedOf(t)
	return named != nil && named.Obj().Pkg() != nil && named.Obj().Pkg().Path() == errgroupPath && named.Obj().Name() == "Group"
}

type errgroupUse struct {
	decl   ast.Node
	waited bool
	limit  bool
}

func errgroupObject(info *types.Info, e ast.Expr) types.Object {
	id, ok := unparen(e).(*ast.Ident)
	if !ok {
		return nil
	}
	obj := info.Uses[id]
	if obj == nil {
		obj = info.Defs[id]
	}
	return obj
}

func localErrgroups(info *types.Info, body *ast.BlockStmt) map[types.Object]*errgroupUse {
	groups := map[types.Object]*errgroupUse{}
	walkOwn(body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.AssignStmt:
			for _, lhs := range x.Lhs {
				if id, ok := lhs.(*ast.Ident); ok && id.Name != "_" {
					if obj := info.Defs[id]; obj != nil && isErrgroupGroup(obj.Type()) {
						groups[obj] = &errgroupUse{decl: x}
					}
				}
			}
		case *ast.ValueSpec:
			for _, id := range x.Names {
				if obj := info.Defs[id]; obj != nil && isErrgroupGroup(obj.Type()) {
					groups[obj] = &errgroupUse{decl: x}
				}
			}
		}
		return true
	})
	return groups
}

var errgroupMethods = []string{"Go", "TryGo", "SetLimit", "Wait"}

type errgroupScan struct {
	info   *types.Info
	groups map[types.Object]*errgroupUse
	called map[*ast.SelectorExpr]bool
	method map[*ast.Ident]bool
	report func(ast.Node, string)
}

func newErrgroupScan(info *types.Info, body ast.Node, groups map[types.Object]*errgroupUse, report func(ast.Node, string)) *errgroupScan {
	s := &errgroupScan{info: info, groups: groups, called: map[*ast.SelectorExpr]bool{}, method: map[*ast.Ident]bool{}, report: report}
	ast.Inspect(body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.CallExpr:
			if sel, ok := unparen(x.Fun).(*ast.SelectorExpr); ok {
				s.called[sel] = true
			}
		case *ast.SelectorExpr:
			if id, ok := unparen(x.X).(*ast.Ident); ok && inSet(errgroupMethods, x.Sel.Name) && groups[info.Uses[id]] != nil {
				s.method[id] = true
			}
		}
		return true
	})
	return s
}

// WHY: 使い方を1つずつ禁じると抜け道が残るので、許す形を並べてそれ以外はすべて止める
func (s *errgroupScan) scan(body ast.Node, inLoop bool) {
	ast.Inspect(body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.ForStmt:
			s.scan(x.Body, true)
			return false
		case *ast.RangeStmt:
			s.scan(x.Body, true)
			return false
		case *ast.FuncLit:
			s.scan(x.Body, true)
			return false
		case *ast.ExprStmt:
			noteDiscardedErrgroupWait(s.info, x.X, s.report)
		case *ast.DeferStmt:
			noteDiscardedErrgroupWait(s.info, x.Call, s.report)
		case *ast.AssignStmt:
			if len(x.Lhs) == 1 && len(x.Rhs) == 1 && isBlank(x.Lhs[0]) {
				noteDiscardedErrgroupWait(s.info, x.Rhs[0], s.report)
			}
		case *ast.Ident:
			if u := s.groups[s.info.Uses[x]]; u != nil && !s.method[x] {
				s.report(x, "errgroup の group "+x.Name+" を Go・TryGo・SetLimit・Wait の呼び出し以外に使っている（渡す・持ち出す・取り出すのは止める）")
			}
		case *ast.SelectorExpr:
			if !s.called[x] && (x.Sel.Name == "Go" || x.Sel.Name == "TryGo") {
				if u := s.groups[errgroupObject(s.info, x.X)]; u != nil {
					s.noteSpawn(u, x, true)
				}
			}
		case *ast.CallExpr:
			s.noteCall(x, inLoop)
		}
		return true
	})
}

func (s *errgroupScan) noteSpawn(u *errgroupUse, at ast.Node, inLoop bool) {
	if inLoop && !u.limit {
		s.report(at, "繰り返しの中（無名関数・メソッド値を含む）で Go を呼ぶ group に、その前の SetLimit が無い（同時の数に上限を置く）")
	}
}

func (s *errgroupScan) noteCall(call *ast.CallExpr, inLoop bool) {
	sel, ok := unparen(call.Fun).(*ast.SelectorExpr)
	if !ok {
		return
	}
	u := s.groups[errgroupObject(s.info, sel.X)]
	if u == nil {
		return
	}
	switch sel.Sel.Name {
	case "Wait":
		u.waited = true
	case "SetLimit":
		if len(call.Args) != 1 {
			return
		}
		if tv, known := s.info.Types[call.Args[0]]; known && tv.Value != nil && constant.Sign(tv.Value) > 0 {
			u.limit = true
			return
		}
		s.report(call, "SetLimit に定数の正の値以外を渡している（0・負の値・変数では同時の数に上限が付かない）")
	case "Go", "TryGo":
		s.noteSpawn(u, call, inLoop)
	}
}

func isErrgroupWait(info *types.Info, e ast.Expr) bool {
	call, ok := unparen(e).(*ast.CallExpr)
	if !ok {
		return false
	}
	sel, ok := unparen(call.Fun).(*ast.SelectorExpr)
	return ok && sel.Sel.Name == "Wait" && isErrgroupGroup(info.TypeOf(sel.X))
}

func noteDiscardedErrgroupWait(info *types.Info, e ast.Expr, report func(ast.Node, string)) {
	if isErrgroupWait(info, e) {
		report(e, "errgroup の Wait の戻り値のエラーを捨てている")
	}
}

func errgroupLocalVarTypes(file *ast.File) map[*ast.Ident]bool {
	exempt := map[*ast.Ident]bool{}
	eachFunc(file, func(_ *ast.FuncType, body *ast.BlockStmt, _ *ast.FuncDecl) {
		if body == nil {
			return
		}
		walkOwn(body, func(n ast.Node) bool {
			spec, ok := n.(*ast.ValueSpec)
			if !ok || len(spec.Values) != 0 {
				return true
			}
			switch t := spec.Type.(type) {
			case *ast.SelectorExpr:
				exempt[t.Sel] = true
			case *ast.Ident:
				exempt[t] = true
			}
			return true
		})
	})
	return exempt
}

func checkErrgroupTypes(p *Program, f *SourceFile) []Violation {
	exempt := errgroupLocalVarTypes(f.AST)
	var out []Violation
	ast.Inspect(f.AST, func(n ast.Node) bool {
		id, ok := n.(*ast.Ident)
		if !ok || exempt[id] {
			return true
		}
		if tn, isType := f.Info.Uses[id].(*types.TypeName); isType && isPkgObject(tn, errgroupPath, "Group") {
			out = append(out, p.report(f, id.Pos(), "errgroup-usage",
				"errgroup.Group を関数の中の var の宣言以外に書いている（引数・戻り値・欄・要素・型引数・パッケージの変数・new・リテラルは止める。WithContext か var で作った変数だけ）"))
		}
		return true
	})
	return out
}

//declscope:shared
func checkErrgroupUsage(p *Program, _ Config) []Violation {
	var out []Violation
	for _, f := range p.Files {
		if f.Info == nil {
			continue
		}
		out = append(out, checkErrgroupTypes(p, f)...)
		eachFunc(f.AST, func(_ *ast.FuncType, body *ast.BlockStmt, _ *ast.FuncDecl) {
			if body == nil {
				return
			}
			report := func(n ast.Node, msg string) { out = append(out, p.report(f, n.Pos(), "errgroup-usage", msg)) }
			groups := localErrgroups(f.Info, body)
			newErrgroupScan(f.Info, body, groups, report).scan(body, false)
			for obj, u := range groups {
				if !u.waited {
					report(u.decl, "errgroup の group "+obj.Name()+" の Wait を呼ばずに関数を抜けている")
				}
			}
		})
	}
	return out
}

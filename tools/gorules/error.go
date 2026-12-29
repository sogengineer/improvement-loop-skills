package main

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"strconv"
	"strings"
)

var errorIface = types.Universe.Lookup("error").Type().Underlying().(*types.Interface)

var errorTextInspectors = map[string]bool{
	"Contains": true, "ContainsAny": true, "HasPrefix": true, "HasSuffix": true, "EqualFold": true,
	"Index": true, "Compare": true, "Count": true, "Fields": true, "Split": true,
}

//declscope:shared
func isError(t types.Type) bool {
	if t == nil {
		return false
	}
	if b, ok := t.(*types.Basic); ok && b.Kind() == types.UntypedNil {
		return false
	}
	if _, ok := t.(*types.Tuple); ok {
		return false
	}
	return types.Implements(t, errorIface)
}

type errorTaint struct {
	info    *types.Info
	strings map[types.Object]bool
}

func newErrorTaint(info *types.Info, file *ast.File) *errorTaint {
	t := &errorTaint{info: info, strings: map[types.Object]bool{}}
	mark := func(lhs []ast.Expr, rhs []ast.Expr) bool {
		changed := false
		if len(lhs) != len(rhs) {
			return false
		}
		for i, l := range lhs {
			id, ok := l.(*ast.Ident)
			if !ok {
				continue
			}
			obj := info.Defs[id]
			if obj == nil {
				obj = info.Uses[id]
			}
			if obj == nil || t.strings[obj] || !isText(obj.Type()) || !t.contains(rhs[i]) {
				continue
			}
			t.strings[obj] = true
			changed = true
		}
		return changed
	}
	for changed := true; changed; {
		changed = false
		ast.Inspect(file, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.AssignStmt:
				changed = mark(x.Lhs, x.Rhs) || changed
			case *ast.ValueSpec:
				names := make([]ast.Expr, 0, len(x.Names))
				for _, name := range x.Names {
					names = append(names, name)
				}
				changed = mark(names, x.Values) || changed
			}
			return true
		})
	}
	return t
}

func (t *errorTaint) contains(e ast.Expr) bool {
	found := false
	ast.Inspect(e, func(n ast.Node) bool {
		if found {
			return false
		}
		if b, ok := n.(*ast.BinaryExpr); ok && (b.Op == token.EQL || b.Op == token.NEQ) {
			return false
		}
		if sel, ok := n.(*ast.SelectorExpr); ok && sel.Sel.Name != "Error" && isError(valueType(t.info, sel.X)) && !isError(valueType(t.info, sel)) {
			return false
		}
		x, ok := n.(ast.Expr)
		if !ok {
			return true
		}
		if isError(valueType(t.info, x)) {
			found = true
		}
		if id, ok := x.(*ast.Ident); ok && t.strings[t.info.Uses[id]] {
			found = true
		}
		return !found
	})
	return found
}

func (t *errorTaint) isErrorOperand(e ast.Expr) bool {
	e = unparen(e)
	if isError(valueType(t.info, e)) {
		return true
	}
	if id, ok := e.(*ast.Ident); ok && t.strings[t.info.Uses[id]] {
		return true
	}
	call, ok := e.(*ast.CallExpr)
	if !ok {
		return false
	}
	if tv, ok := t.info.Types[call.Fun]; ok && tv.IsType() && len(call.Args) == 1 {
		return t.isErrorOperand(call.Args[0])
	}
	sel, ok := unparen(call.Fun).(*ast.SelectorExpr)
	return ok && sel.Sel.Name == "Error" && isError(valueType(t.info, sel.X))
}

func errorfVerbs(format string) map[int][]rune {
	verbs := map[int][]rune{}
	arg := 0
	index := func(rs []rune, i int) int {
		if i < len(rs) && rs[i] == '[' {
			end := i + 1
			for end < len(rs) && rs[end] != ']' {
				end++
			}
			if n, err := strconv.Atoi(string(rs[i+1 : min(end, len(rs))])); err == nil && n > 0 {
				arg = n - 1
			}
			return end + 1
		}
		return i
	}
	rs := []rune(format)
	for i := 0; i < len(rs); i++ {
		if rs[i] != '%' {
			continue
		}
		i++
		for i < len(rs) && strings.ContainsRune("+-# 0", rs[i]) {
			i++
		}
		i = index(rs, i)
		for i < len(rs) && (rs[i] == '*' || rs[i] == '.' || (rs[i] >= '0' && rs[i] <= '9')) {
			if rs[i] == '*' {
				arg++
			}
			i++
			i = index(rs, i)
		}
		if i >= len(rs) {
			break
		}
		if rs[i] != '%' {
			verbs[arg] = append(verbs[arg], rs[i])
			arg++
		}
	}
	return verbs
}

// WHY: 2つの言葉の文で包む口を見ないと、fmt.Errorf から移した所で %v に替えても鳴らず、原因までの鎖が切れる
func errorfFormats(fn *types.Func) int {
	switch {
	case isPkgFunc(fn, "fmt", "Errorf"):
		return 1
	case fn != nil && fn.Name() == "Errorf" && fn.Pkg() != nil && strings.HasSuffix(fn.Pkg().Path(), "/i18n/domain/message"):
		return 2
	}
	return 0
}

func (p *Program) checkErrorf(f *SourceFile, t *errorTaint, call *ast.CallExpr, formats int) []Violation {
	var out []Violation
	if len(call.Args) < formats {
		return nil
	}
	for i, arg := range call.Args[formats:] {
		switch {
		case isError(valueType(f.Info, arg)):
			wrapped := !call.Ellipsis.IsValid()
			for _, format := range call.Args[:formats] {
				var verbs []rune
				if tv, ok := f.Info.Types[format]; ok && tv.Value != nil && tv.Value.Kind() == constant.String {
					verbs = errorfVerbs(constant.StringVal(tv.Value))[i]
				}
				wrapped = wrapped && len(verbs) > 0 && strings.Trim(string(verbs), "w") == ""
			}
			if !wrapped {
				out = append(out, p.report(f, arg.Pos(), "error-wrap", "エラーを %w 以外で包み直している"))
			}
		case t.contains(arg):
			out = append(out, p.report(f, arg.Pos(), "error-wrap", "エラーを文字列にして作り直している"))
		}
	}
	return out
}

//declscope:shared
func checkErrorWrap(p *Program, _ Config) []Violation {
	var out []Violation
	for _, f := range p.Files {
		if f.Info == nil {
			continue
		}
		info := f.Info
		t := newErrorTaint(info, f.AST)
		ast.Inspect(f.AST, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.CallExpr:
				fn := calledFunc(info, x)
				if formats := errorfFormats(fn); formats > 0 {
					out = append(out, p.checkErrorf(f, t, x, formats)...)
				}
				isNew := isPkgFunc(fn, "errors", "New")
				isText := fn != nil && fn.Pkg() != nil && (fn.Pkg().Path() == "strings" || fn.Pkg().Path() == "bytes") && errorTextInspectors[fn.Name()]
				for _, arg := range x.Args {
					switch {
					case isNew && t.contains(arg):
						out = append(out, p.report(f, arg.Pos(), "error-wrap", "エラーを文字列にして作り直している"))
					case isText && t.contains(arg):
						out = append(out, p.report(f, arg.Pos(), "error-wrap", "エラーの文字を調べて見分けている"))
					}
				}
			case *ast.CompositeLit:
				out = append(out, p.checkErrorLit(f, t, x)...)
			case *ast.TypeAssertExpr:
				if isError(valueType(info, x.X)) {
					out = append(out, p.report(f, x.Pos(), "error-wrap", "エラーを型の判定で見分けている（errors.As を使う）"))
				}
			case *ast.BinaryExpr:
				if x.Op != token.EQL && x.Op != token.NEQ {
					return true
				}
				if (t.isErrorOperand(x.X) && !isNilExpr(info, x.Y)) || (t.isErrorOperand(x.Y) && !isNilExpr(info, x.X)) {
					out = append(out, p.report(f, x.OpPos, "error-wrap", "エラーを "+x.Op.String()+" で比べている"))
				}
			case *ast.SwitchStmt:
				out = append(out, p.checkErrorSwitch(f, t, x)...)
			}
			return true
		})
	}
	return out
}

func (p *Program) checkErrorLit(f *SourceFile, t *errorTaint, x *ast.CompositeLit) []Violation {
	info := f.Info
	lit := valueType(info, x)
	if lit == nil || (!isError(lit) && !isError(types.NewPointer(lit))) {
		return nil
	}
	var out []Violation
	for _, elt := range x.Elts {
		if kv, ok := elt.(*ast.KeyValueExpr); ok {
			elt = kv.Value
		}
		if !isError(valueType(info, elt)) && t.contains(elt) {
			out = append(out, p.report(f, elt.Pos(), "error-wrap", "エラーを文字列にして自前のエラーの型で作り直している"))
		}
	}
	return out
}

func (p *Program) checkErrorSwitch(f *SourceFile, t *errorTaint, x *ast.SwitchStmt) []Violation {
	if x.Tag == nil || !t.isErrorOperand(x.Tag) {
		return nil
	}
	var out []Violation
	for _, stmt := range x.Body.List {
		clause, ok := stmt.(*ast.CaseClause)
		if !ok {
			continue
		}
		for _, e := range clause.List {
			if !isNilExpr(f.Info, e) {
				out = append(out, p.report(f, e.Pos(), "error-wrap", "エラーを switch の case で比べている"))
			}
		}
	}
	return out
}

func returnsError(info *types.Info, call *ast.CallExpr) bool {
	tv, ok := info.Types[call]
	if !ok {
		return false
	}
	if tuple, ok := tv.Type.(*types.Tuple); ok {
		for i := 0; i < tuple.Len(); i++ {
			if isError(tuple.At(i).Type()) {
				return true
			}
		}
		return false
	}
	return tv.IsValue() && isError(tv.Type)
}

//declscope:shared
func discardsError(info *types.Info, lhs, rhs []ast.Expr) bool {
	if len(rhs) == 1 && len(lhs) > 1 {
		call, ok := unparen(rhs[0]).(*ast.CallExpr)
		if !ok {
			return false
		}
		tuple, ok := info.Types[call].Type.(*types.Tuple)
		if !ok {
			return false
		}
		for i, l := range lhs {
			if isBlank(l) && i < tuple.Len() && isError(tuple.At(i).Type()) {
				return true
			}
		}
		return false
	}
	for i, l := range lhs {
		if isBlank(l) && i < len(rhs) && isError(valueType(info, rhs[i])) {
			return true
		}
	}
	return false
}

type errorDiscard struct {
	node   ast.Node
	detail string
}

//declscope:shared
func checkErrorDiscard(p *Program, _ Config) []Violation {
	var out []Violation
	for _, f := range p.Files {
		if f.Info == nil {
			continue
		}
		info := f.Info
		var found []errorDiscard
		ast.Inspect(f.AST, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.ExprStmt:
				if call, ok := unparen(x.X).(*ast.CallExpr); ok && returnsError(info, call) {
					found = append(found, errorDiscard{x, "エラーを含む戻り値を受けていない"})
				}
			case *ast.DeferStmt:
				if returnsError(info, x.Call) {
					found = append(found, errorDiscard{x, "defer でエラーを含む戻り値を捨てている"})
				}
			case *ast.GoStmt:
				if returnsError(info, x.Call) {
					found = append(found, errorDiscard{x, "go でエラーを含む戻り値を捨てている"})
				}
			case *ast.AssignStmt:
				if discardsError(info, x.Lhs, x.Rhs) {
					found = append(found, errorDiscard{x, "エラーを _ で捨てている"})
				}
			case *ast.ValueSpec:
				names := make([]ast.Expr, 0, len(x.Names))
				for _, name := range x.Names {
					names = append(names, name)
				}
				if discardsError(info, names, x.Values) {
					found = append(found, errorDiscard{x, "エラーを _ で捨てている"})
				}
			}
			return true
		})
		why := whyCommentLines(p, f)
		perLine := map[int]int{}
		for _, d := range found {
			perLine[p.Fset.Position(d.node.Pos()).Line]++
		}
		for _, d := range found {
			start, end := p.Fset.Position(d.node.Pos()).Line, p.Fset.Position(d.node.End()).Line
			if perLine[start] == 1 && (why[start] || why[end]) {
				continue
			}
			detail := d.detail
			if perLine[start] > 1 && (why[start] || why[end]) {
				detail += "（1行に捨てる文が2つ以上あり、WHY: がどれの理由か決まらない）"
			}
			out = append(out, p.report(f, d.node.Pos(), "error-discard", detail))
		}
	}
	return out
}

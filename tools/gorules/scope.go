//declscope:core
//declscope:shared

package main

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"
	"unicode"
)

type unit struct {
	info  *types.Info
	files []*SourceFile
}

func (p *Program) units() []*unit {
	var out []*unit
	byInfo := map[*types.Info]*unit{}
	for _, f := range p.Files {
		if f.Info == nil {
			continue
		}
		u := byInfo[f.Info]
		if u == nil {
			u = &unit{info: f.Info}
			byInfo[f.Info] = u
			out = append(out, u)
		}
		u.files = append(u.files, f)
	}
	return out
}

func (p *Program) fileOf(pos token.Pos) *SourceFile {
	if !pos.IsValid() {
		return nil
	}
	return p.byAbs[p.Fset.Position(pos).Filename]
}

func inLayers(f *SourceFile, layers ...string) bool {
	for _, l := range layers {
		if f.Layer == l {
			return true
		}
	}
	return false
}

func isExported(name string) bool {
	for _, r := range name {
		return unicode.IsUpper(r)
	}
	return false
}

func words(name string) []string {
	var out []string
	for _, part := range strings.Split(name, "_") {
		if part != "" {
			out = append(out, camelWords(part)...)
		}
	}
	return out
}

//declscope:private
func camelWords(name string) []string {
	r := []rune(name)
	var out []string
	start := 0
	for i := 1; i < len(r); i++ {
		boundary := unicode.IsUpper(r[i]) && (unicode.IsLower(r[i-1]) || unicode.IsDigit(r[i-1]) ||
			(i+1 < len(r) && unicode.IsLower(r[i+1]) && unicode.IsUpper(r[i-1])))
		if boundary {
			out = append(out, strings.ToLower(string(r[start:i])))
			start = i
		}
	}
	return append(out, strings.ToLower(string(r[start:])))
}

func inSet(set []string, s string) bool {
	for _, x := range set {
		if x == s {
			return true
		}
	}
	return false
}

func namedOf(t types.Type) *types.Named {
	n, _ := deref(t).(*types.Named)
	return n
}

func implementsIface(t types.Type, iface *types.Interface) bool {
	return types.Implements(t, iface) || types.Implements(types.NewPointer(t), iface)
}

func walkOwn(n ast.Node, fn func(ast.Node) bool) {
	ast.Inspect(n, func(x ast.Node) bool {
		if _, lit := x.(*ast.FuncLit); lit && x != n {
			return false
		}
		return fn(x)
	})
}

func eachFunc(file *ast.File, fn func(typ *ast.FuncType, body *ast.BlockStmt, decl *ast.FuncDecl)) {
	ast.Inspect(file, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FuncDecl:
			fn(x.Type, x.Body, x)
		case *ast.FuncLit:
			fn(x.Type, x.Body, nil)
		}
		return true
	})
}

func (u *unit) interfaces() []*types.Interface {
	var out []*types.Interface
	seen := map[types.Type]bool{}
	add := func(obj types.Object) {
		if tn, ok := obj.(*types.TypeName); ok && !seen[tn.Type()] {
			seen[tn.Type()] = true
			if iface, isIface := tn.Type().Underlying().(*types.Interface); isIface && iface.NumMethods() > 0 {
				out = append(out, iface)
			}
		}
	}
	pkgs := map[*types.Package]bool{}
	for _, obj := range u.info.Defs {
		add(obj)
		if obj != nil && obj.Pkg() != nil {
			pkgs[obj.Pkg()] = true
		}
	}
	for _, obj := range u.info.Uses {
		add(obj)
	}
	for pkg := range pkgs {
		for _, imported := range pkg.Imports() {
			for _, name := range imported.Scope().Names() {
				add(imported.Scope().Lookup(name))
			}
		}
	}
	return out
}

func satisfiesInterfaceMethod(ifaces []*types.Interface, recv types.Type, name string) bool {
	for _, iface := range ifaces {
		for i := 0; i < iface.NumMethods(); i++ {
			if iface.Method(i).Name() == name && implementsIface(deref(recv), iface) {
				return true
			}
		}
	}
	return false
}

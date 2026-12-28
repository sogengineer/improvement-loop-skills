package main

import (
	"go/ast"
	"go/constant"
	"go/types"
)

func domainStruct(p *Program, t types.Type) *types.Named {
	named := namedOf(t)
	if named == nil || named.Obj().Pkg() == nil {
		return nil
	}
	if _, isStruct := named.Underlying().(*types.Struct); !isStruct {
		return nil
	}
	if decl := p.fileOf(named.Obj().Pos()); decl != nil && decl.Layer == "domain" {
		return named
	}
	return nil
}

func domainValue(p *Program, t types.Type) *types.Named {
	if _, pointer := t.(*types.Pointer); pointer {
		return nil
	}
	return domainStruct(p, t)
}

func sliceElemDomain(p *Program, info *types.Info, e ast.Expr) *types.Named {
	if s, ok := info.TypeOf(e).(*types.Slice); ok {
		return domainValue(p, s.Elem())
	}
	return nil
}

// WHY: map の無いキーや型引数のゼロ値まで止めると、domain の値を持つこと自体ができなくなる
func domainZeroValue(p *Program, info *types.Info, n ast.Node) (*types.Named, ast.Node) {
	switch x := n.(type) {
	case *ast.FuncType:
		if x.Results == nil {
			return nil, nil
		}
		for _, field := range x.Results.List {
			if len(field.Names) > 0 {
				if named := domainValue(p, info.TypeOf(field.Type)); named != nil {
					return named, field
				}
			}
		}
	case *ast.ArrayType:
		if x.Len != nil {
			return domainValue(p, info.TypeOf(x.Elt)), x
		}
	case *ast.CallExpr:
		if isBuiltin(info, x, "make") && len(x.Args) >= 2 {
			if tv, known := info.Types[x.Args[1]]; !known || tv.Value == nil || constant.Sign(tv.Value) != 0 {
				return sliceElemDomain(p, info, x.Args[0]), x
			}
		}
	}
	return nil, nil
}

// WHY: 複合リテラルだけを見ると、new・var の宣言・型の変換で NewX を通さずに作れる
func domainConstruction(p *Program, info *types.Info, n ast.Node) (*types.Named, ast.Node) {
	switch x := n.(type) {
	case *ast.CompositeLit:
		return domainStruct(p, info.TypeOf(x)), x
	case *ast.CallExpr:
		if isBuiltinNew(info, x) && len(x.Args) == 1 {
			return domainValue(p, info.TypeOf(x.Args[0])), x
		}
		if tv, ok := info.Types[x.Fun]; ok && tv.IsType() && len(x.Args) == 1 {
			return domainValue(p, tv.Type), x
		}
	case *ast.ValueSpec:
		if x.Type != nil && len(x.Values) == 0 {
			return domainValue(p, info.TypeOf(x.Type)), x
		}
	}
	return nil, nil
}

//declscope:shared
func checkDomainConstructViaNew(p *Program, _ Config) []Violation {
	var out []Violation
	for _, f := range p.Files {
		if f.Test || f.Info == nil || f.Layer == "domain" {
			continue
		}
		ast.Inspect(f.AST, func(n ast.Node) bool {
			named, at := domainConstruction(p, f.Info, n)
			if named == nil {
				named, at = domainZeroValue(p, f.Info, n)
			}
			if named != nil {
				out = append(out, p.report(f, at.Pos(), "domain-construct-via-new",
					"domain の型 "+named.Obj().Name()+" を NewX を通さずに作っている"))
			}
			return true
		})
	}
	return out
}

//declscope:shared
func checkDomainExportedFields(p *Program, _ Config) []Violation {
	var out []Violation
	for _, f := range p.Files {
		if f.Test || f.Layer != "domain" {
			continue
		}
		ast.Inspect(f.AST, func(n ast.Node) bool {
			spec, ok := n.(*ast.TypeSpec)
			if !ok {
				return true
			}
			st, ok := spec.Type.(*ast.StructType)
			if !ok {
				return true
			}
			for _, field := range st.Fields.List {
				if len(field.Names) == 0 && isExported(embeddedName(field.Type)) {
					out = append(out, p.report(f, field.Pos(), "domain-exported-fields",
						"domain の型 "+spec.Name.Name+" に公開の型 "+embeddedName(field.Type)+" を埋め込んでいる（公開の欄として外から見える）"))
				}
				for _, name := range field.Names {
					if isExported(name.Name) {
						out = append(out, p.report(f, name.Pos(), "domain-exported-fields",
							"domain の型 "+spec.Name.Name+" の欄 "+name.Name+" が公開"))
					}
				}
			}
			return true
		})
	}
	return out
}

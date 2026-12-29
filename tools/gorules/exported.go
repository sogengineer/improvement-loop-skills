package main

import (
	"go/ast"
	"go/types"
)

type exportedScan struct {
	p      *Program
	f      *SourceFile
	used   map[types.Object]bool
	ifaces []*types.Interface
	out    []Violation
}

func (s *exportedScan) report(id *ast.Ident, kind string) {
	s.out = append(s.out, s.p.report(s.f, id.Pos(), "unreachable-exported", "公開の"+kind+" "+id.Name+" が本番のコードから使われていない"))
}

func (s *exportedScan) unused(id *ast.Ident) bool {
	obj := s.f.Info.Defs[id]
	return isExported(id.Name) && obj != nil && !s.used[obj]
}

func (s *exportedScan) funcDecl(x *ast.FuncDecl) {
	if !s.unused(x.Name) {
		return
	}
	if x.Recv != nil && len(x.Recv.List) > 0 {
		recv := s.f.Info.TypeOf(x.Recv.List[0].Type)
		// WHY: errors.Is と errors.As は名の無い口で Unwrap を呼ぶので、名のある口だけを見ると使われていない物に見える
		if satisfiesInterfaceMethod(s.ifaces, recv, x.Name.Name) || (x.Name.Name == "Unwrap" && isError(recv)) {
			return
		}
	}
	s.report(x.Name, "関数")
}

func (s *exportedScan) structFields(st *ast.StructType) {
	for _, field := range st.Fields.List {
		for _, id := range field.Names {
			if field.Tag == nil && s.unused(id) {
				s.report(id, "フィールド")
			}
		}
	}
}

func (s *exportedScan) typeSpec(ts *ast.TypeSpec) {
	if s.unused(ts.Name) {
		s.report(ts.Name, "型")
	}
	if st, ok := ts.Type.(*ast.StructType); ok {
		s.structFields(st)
	}
}

func (s *exportedScan) genDecl(x *ast.GenDecl) {
	for _, spec := range x.Specs {
		switch sp := spec.(type) {
		case *ast.ValueSpec:
			for _, id := range sp.Names {
				if s.unused(id) {
					s.report(id, "変数・定数")
				}
			}
		case *ast.TypeSpec:
			s.typeSpec(sp)
		}
	}
}

//declscope:shared
func checkUnreachableExported(p *Program, _ Config) []Violation {
	used := map[types.Object]bool{}
	ifaces := map[*SourceFile][]*types.Interface{}
	for _, u := range p.units() {
		owned := map[*SourceFile]bool{}
		all := u.interfaces()
		for _, f := range u.files {
			owned[f] = !f.Test
			ifaces[f] = all
		}
		for id, obj := range u.info.Uses {
			if owned[p.fileOf(id.Pos())] {
				used[obj] = true
			}
		}
	}
	var out []Violation
	for _, f := range p.Files {
		if f.Test || f.Info == nil || f.Module == nil {
			continue
		}
		s := &exportedScan{p: p, f: f, used: used, ifaces: ifaces[f]}
		for _, d := range f.AST.Decls {
			switch x := d.(type) {
			case *ast.FuncDecl:
				s.funcDecl(x)
			case *ast.GenDecl:
				s.genDecl(x)
			}
		}
		out = append(out, s.out...)
	}
	return out
}

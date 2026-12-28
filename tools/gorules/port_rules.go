//declscope:namespace port

package main

import (
	"fmt"
	"go/ast"
	"go/types"
	"strings"
)

//declscope:shared
func checkConstructorReturnsPort(p *Program, _ Config) []Violation {
	idx := p.portIndex()
	external := p.portExternalUses()
	var out []Violation
	for _, u := range p.units() {
		for _, f := range u.files {
			if f.Layer != "infrastructure" || f.Test {
				continue
			}
			implementsPort := func(t types.Type) bool {
				for _, port := range idx.ports {
					if implementsIface(t, port.obj.Type().Underlying().(*types.Interface)) {
						return true
					}
				}
				return false
			}
			for _, d := range f.AST.Decls {
				switch x := d.(type) {
				case *ast.FuncDecl:
					if x.Recv != nil || !isExported(x.Name.Name) || !strings.HasPrefix(x.Name.Name, "New") {
						continue
					}
					fn, ok := f.Info.Defs[x.Name].(*types.Func)
					if !ok {
						continue
					}
					results := fn.Type().(*types.Signature).Results()
					for i := 0; i < results.Len(); i++ {
						named := namedOf(results.At(i).Type())
						if named != nil && !types.IsInterface(named) && named.Obj().Pkg() == fn.Pkg() && implementsPort(named) {
							out = append(out, p.report(f, x.Pos(), "constructor-returns-port",
								fmt.Sprintf("%s が口でなく具体の型 %s を返している", x.Name.Name, named.Obj().Name())))
						}
					}
				case *ast.GenDecl:
					for _, spec := range x.Specs {
						ts, ok := spec.(*ast.TypeSpec)
						if !ok || !isExported(ts.Name.Name) {
							continue
						}
						obj, ok := f.Info.Defs[ts.Name].(*types.TypeName)
						if !ok || types.IsInterface(obj.Type()) || ts.Assign.IsValid() {
							continue
						}
						if _, isStruct := obj.Type().Underlying().(*types.Struct); isStruct && !external[obj] && implementsPort(obj.Type()) {
							out = append(out, p.report(f, ts.Pos(), "constructor-returns-port",
								fmt.Sprintf("口を満たす実装の型 %s を公開している", ts.Name.Name)))
						}
					}
				}
			}
		}
	}
	return out
}

//declscope:shared
func checkPortNeedsSubstitute(p *Program, _ Config) []Violation {
	var out []Violation
	for _, pt := range p.portIndex().sorted() {
		prod, test := pt.split()
		name := pt.obj.Name()
		switch {
		case len(prod) == 0:
			out = append(out, p.report(pt.file, pt.obj.Pos(), "port-needs-substitute", fmt.Sprintf("口 %s に本番の実装が無い", name)))
		case len(prod) == 1 && len(test) == 0:
			out = append(out, p.report(pt.file, pt.obj.Pos(), "port-needs-substitute",
				fmt.Sprintf("口 %s の実装が本番の1つだけで、テストの替え玉が無い", name)))
		}
	}
	return out
}

//declscope:shared
func checkOneFakePerPort(p *Program, _ Config) []Violation {
	var out []Violation
	for _, pt := range p.portIndex().sorted() {
		_, fakes := pt.split()
		if len(fakes) < 2 {
			continue
		}
		out = append(out, p.report(pt.file, pt.obj.Pos(), "one-fake-per-port",
			fmt.Sprintf("口 %s の替え玉がテストに %d 個ある", pt.obj.Name(), len(fakes))))
		for _, fake := range fakes {
			out = append(out, p.report(fake.file, fake.pos, "one-fake-per-port",
				fmt.Sprintf("口 %s の替え玉 %s が複数ある", pt.obj.Name(), fake.name)))
		}
	}
	return out
}

func portTechWord(cfg Config, name string) string {
	for _, w := range words(name) {
		if inSet(cfg.TechWords, w) {
			return w
		}
	}
	return ""
}

//declscope:shared
func checkPortTechWords(p *Program, cfg Config) []Violation {
	var out []Violation
	for _, f := range p.Files {
		if f.Test || !inLayers(f, "domain", "application") {
			continue
		}
		ast.Inspect(f.AST, func(n ast.Node) bool {
			ts, ok := n.(*ast.TypeSpec)
			if !ok {
				return true
			}
			iface, ok := ts.Type.(*ast.InterfaceType)
			if !ok || iface.Methods == nil {
				return true
			}
			var hasInsert, hasUpdate bool
			if w := portTechWord(cfg, ts.Name.Name); w != "" {
				out = append(out, p.report(f, ts.Pos(), "port-tech-words", fmt.Sprintf("口の名 %s に技術の語 %s がある", ts.Name.Name, w)))
			}
			for _, m := range iface.Methods.List {
				for _, name := range m.Names {
					first := words(name.Name)[0]
					hasInsert = hasInsert || first == "insert"
					hasUpdate = hasUpdate || first == "update"
					if w := portTechWord(cfg, name.Name); w != "" {
						out = append(out, p.report(f, name.Pos(), "port-tech-words",
							fmt.Sprintf("口 %s のメソッド %s に技術の語 %s がある", ts.Name.Name, name.Name, w)))
					}
				}
			}
			if hasInsert && hasUpdate {
				out = append(out, p.report(f, ts.Pos(), "port-tech-words", fmt.Sprintf("口 %s に Insert と Update が並んでいる", ts.Name.Name)))
			}
			return true
		})
	}
	return out
}

var portWriteVerbs = []string{"save", "write", "append", "delete", "update", "put", "insert", "remove"}

//declscope:shared
func checkReadPortNoWrites(p *Program, cfg Config) []Violation {
	ports, missing := p.resolvePortSet(cfg.ReadPorts, "read-port-no-writes", "ReadPorts")
	out := missing
	for tn := range ports {
		iface, ok := tn.Type().Underlying().(*types.Interface)
		if !ok {
			continue
		}
		for i := 0; i < iface.NumMethods(); i++ {
			m := iface.Method(i)
			f := p.fileOf(m.Pos())
			if f != nil && inSet(portWriteVerbs, words(m.Name())[0]) {
				out = append(out, p.report(f, m.Pos(), "read-port-no-writes",
					fmt.Sprintf("読みだけの口 %s に書き込みのメソッド %s がある", tn.Name(), m.Name())))
			}
		}
	}
	return out
}

//declscope:shared
func checkPortPlacement(p *Program, _ Config) []Violation {
	var out []Violation
	for _, f := range p.Files {
		if f.Layer != "infrastructure" {
			continue
		}
		named := map[ast.Expr]bool{}
		ast.Inspect(f.AST, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.TypeSpec:
				_, literal := unparen(x.Type).(*ast.InterfaceType)
				declared := literal
				if f.Info != nil {
					if obj := f.Info.Defs[x.Name]; obj != nil {
						declared = declared || types.IsInterface(obj.Type())
					}
				}
				if declared {
					named[unparen(x.Type)] = true
					out = append(out, p.report(f, x.Pos(), "port-placement",
						fmt.Sprintf("infrastructure にインターフェース %s を宣言している", x.Name.Name)))
				}
			case *ast.InterfaceType:
				if !named[x] && x.Methods != nil && len(x.Methods.List) > 0 {
					out = append(out, p.report(f, x.Pos(), "port-placement", "infrastructure に名前の無いインターフェース（口）を書いている"))
				}
			}
			return true
		})
	}
	return out
}

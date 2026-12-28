package main

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"sort"
	"strings"
)

var recordExecFuncs = map[string][]string{
	"os/exec": {"Command", "CommandContext", "Run", "Start", "Output", "CombinedOutput"},
	"os":      {"StartProcess"},
	"syscall": {"Exec", "ForkExec", "StartProcess"},
}

type recordSite struct {
	name string
	body ast.Node
	pos  token.Pos
	file *SourceFile
}

func isRecordExec(fn *types.Func) bool {
	if fn == nil || fn.Pkg() == nil {
		return false
	}
	return isPkgFunc(fn, fn.Pkg().Path(), recordExecFuncs[fn.Pkg().Path()]...)
}

func (p *Program) recordImpls(ports portSet, sites map[*types.Func]recordSite) []recordSite {
	var out []recordSite
	for _, pkg := range p.Packages {
		if pkg == nil {
			continue
		}
		for _, name := range pkg.Scope().Names() {
			tn, ok := pkg.Scope().Lookup(name).(*types.TypeName)
			if !ok || types.IsInterface(tn.Type()) {
				continue
			}
			for port := range ports {
				iface, isIface := port.Type().Underlying().(*types.Interface)
				ptr := types.NewPointer(tn.Type())
				if port != tn && (!isIface || (!types.Implements(tn.Type(), iface) && !types.Implements(ptr, iface))) {
					continue
				}
				var names []string
				if isIface {
					for i := 0; i < iface.NumMethods(); i++ {
						names = append(names, iface.Method(i).Name())
					}
				} else {
					mset := types.NewMethodSet(ptr)
					for i := 0; i < mset.Len(); i++ {
						names = append(names, mset.At(i).Obj().Name())
					}
				}
				for _, m := range names {
					obj, _, _ := types.LookupFieldOrMethod(ptr, true, tn.Pkg(), m)
					if fn, ok := obj.(*types.Func); ok {
						if site, ok := sites[fn.Origin()]; ok {
							out = append(out, site)
						}
					}
				}
			}
		}
	}
	return out
}

func inRecordPortPackage(f *SourceFile, cfg Config) bool {
	for _, dir := range cfg.RecordPortPackages {
		if f.Dir == dir || strings.HasSuffix(f.Dir, "/"+dir) {
			return true
		}
	}
	return false
}

//declscope:shared
func checkRecordExec(p *Program, cfg Config) []Violation {
	if len(p.ownPorts(cfg.RecordPorts)) == 0 {
		// WHY: 層の有無で鳴らすと、記録の口を作る前のリポジトリの検査が必ず落ちる
		for _, f := range p.Files {
			if f.Module != nil && f.Module.Path != selfModule && inRecordPortPackage(f, cfg) {
				return []Violation{p.report(f, f.AST.Package, "record-exec",
					"記録の口のパッケージ（"+f.Dir+"）があるのに RecordPorts が空で、口を通さずに書く記録を見張れない。記録を書き換える口を rules.go の RecordPorts に名指しする")}
			}
		}
		return nil
	}
	ports, out := p.resolvePortSet(cfg.RecordPorts, "record-exec", "RecordPorts")
	sites := map[*types.Func]recordSite{}
	var bodies []recordSite
	for _, f := range p.Files {
		if f.Info == nil {
			continue
		}
		for _, d := range f.AST.Decls {
			switch decl := d.(type) {
			case *ast.FuncDecl:
				if decl.Body == nil {
					continue
				}
				site := recordSite{name: decl.Name.Name, body: decl.Body, pos: decl.Pos(), file: f}
				if fn, ok := f.Info.Defs[decl.Name].(*types.Func); ok {
					sites[fn] = site
				}
				bodies = append(bodies, site)
			case *ast.GenDecl:
				for _, spec := range decl.Specs {
					vs, ok := spec.(*ast.ValueSpec)
					if !ok {
						continue
					}
					for i, v := range vs.Values {
						if lit, ok := unparen(v).(*ast.FuncLit); ok && i < len(vs.Names) {
							bodies = append(bodies, recordSite{name: vs.Names[i].Name, body: lit.Body, pos: lit.Pos(), file: f})
						}
					}
				}
			}
		}
	}
	var records []recordSite
	for _, site := range bodies {
		if usesRecordPort(site.file.Info, site.body, ports) {
			records = append(records, site)
		}
	}
	records = append(records, p.recordImpls(ports, sites)...)
	sort.Slice(records, func(i, j int) bool { return records[i].pos < records[j].pos })
	for _, record := range records {
		seen := map[token.Pos]bool{}
		queue := []recordSite{record}
		for len(queue) > 0 {
			site := queue[0]
			queue = queue[1:]
			if seen[site.pos] {
				continue
			}
			seen[site.pos] = true
			ast.Inspect(site.body, func(n ast.Node) bool {
				var fn *types.Func
				switch x := n.(type) {
				case *ast.CallExpr:
					fn = calledFunc(site.file.Info, x)
				case *ast.Ident:
					fn, _ = site.file.Info.Uses[x].(*types.Func)
				default:
					return true
				}
				if fn == nil {
					return true
				}
				fn = fn.Origin()
				if _, isCall := n.(*ast.CallExpr); isCall && isRecordExec(fn) {
					out = append(out, p.report(site.file, n.Pos(), "record-exec",
						fmt.Sprintf("記録を書き換える処理（%s）の中で外のコマンド（%s.%s）を起こしている", record.name, fn.Pkg().Name(), fn.Name())))
				}
				if next, ok := sites[fn]; ok {
					queue = append(queue, next)
				}
				return true
			})
		}
	}
	return out
}

func usesRecordPort(info *types.Info, body ast.Node, ports portSet) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok {
			if s := info.Selections[sel]; s != nil {
				if fn, ok := s.Obj().(*types.Func); ok && ports.owns(s.Recv(), fn) {
					found = true
				}
			}
		}
		return !found
	})
	return found
}

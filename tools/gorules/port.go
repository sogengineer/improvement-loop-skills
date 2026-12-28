package main

import (
	"fmt"
	"go/token"
	"go/types"
	"sort"
	"strings"
)

type portImpl struct {
	file *SourceFile
	pos  token.Pos
	name string
}

type port struct {
	obj   *types.TypeName
	file  *SourceFile
	impls map[token.Pos]portImpl
}

type portIndex struct {
	ports  map[string]*port
	byUnit map[*unit][]*types.TypeName
}

func (p *Program) portOf(obj types.Object) (*SourceFile, *types.Interface) {
	tn, ok := obj.(*types.TypeName)
	if !ok || tn.IsAlias() || tn.Pkg() == nil || tn.Parent() != tn.Pkg().Scope() {
		return nil, nil
	}
	iface, ok := tn.Type().Underlying().(*types.Interface)
	if !ok || iface.NumMethods() == 0 || !iface.IsMethodSet() {
		return nil, nil
	}
	f := p.fileOf(tn.Pos())
	if f == nil || f.Test || !inLayers(f, "domain", "application") {
		return nil, nil
	}
	return f, iface
}

func (p *Program) portIndex() *portIndex {
	idx := &portIndex{ports: map[string]*port{}, byUnit: map[*unit][]*types.TypeName{}}
	owned := map[*unit]map[*SourceFile]bool{}
	for _, u := range p.units() {
		owned[u] = map[*SourceFile]bool{}
		for _, f := range u.files {
			owned[u][f] = !f.Test
		}
	}
	for _, u := range p.units() {
		seen := map[*types.TypeName]bool{}
		note := func(obj types.Object, canonical bool) {
			f, _ := p.portOf(obj)
			if f == nil {
				return
			}
			tn := obj.(*types.TypeName)
			if !seen[tn] {
				seen[tn] = true
				idx.byUnit[u] = append(idx.byUnit[u], tn)
			}
			key := tn.Pkg().Path() + "." + tn.Name()
			if idx.ports[key] == nil {
				idx.ports[key] = &port{obj: tn, file: f, impls: map[token.Pos]portImpl{}}
			}
			if canonical {
				idx.ports[key].obj = tn
			}
		}
		for _, obj := range u.info.Defs {
			note(obj, obj != nil && owned[u][p.fileOf(obj.Pos())])
		}
		for _, obj := range u.info.Uses {
			note(obj, false)
		}
	}
	for _, u := range p.units() {
		candidates := map[string]*types.TypeName{}
		for key, pt := range idx.ports {
			candidates[key] = pt.obj
		}
		for _, tn := range idx.byUnit[u] {
			candidates[tn.Pkg().Path()+"."+tn.Name()] = tn
		}
		for _, obj := range u.info.Defs {
			p.notePortImpl(idx, candidates, obj)
		}
	}
	return idx
}

func (p *Program) notePortImpl(idx *portIndex, candidates map[string]*types.TypeName, obj types.Object) {
	tn, ok := obj.(*types.TypeName)
	if !ok || tn.IsAlias() || types.IsInterface(tn.Type()) {
		return
	}
	named, ok := tn.Type().(*types.Named)
	f := p.fileOf(tn.Pos())
	if !ok || named.TypeParams().Len() > 0 || f == nil {
		return
	}
	for key, port := range candidates {
		if implementsIface(tn.Type(), port.Type().Underlying().(*types.Interface)) {
			idx.ports[key].impls[tn.Pos()] = portImpl{file: f, pos: tn.Pos(), name: tn.Name()}
		}
	}
}

func (idx *portIndex) sorted() []*port {
	out := make([]*port, 0, len(idx.ports))
	for _, pt := range idx.ports {
		out = append(out, pt)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].obj.Pos() < out[j].obj.Pos() })
	return out
}

func (pt *port) split() (prod, test []portImpl) {
	for _, im := range pt.impls {
		if im.file.Test {
			test = append(test, im)
		} else {
			prod = append(prod, im)
		}
	}
	sort.Slice(test, func(i, j int) bool { return test[i].pos < test[j].pos })
	return prod, test
}

func (p *Program) portExternalUses() map[types.Object]bool {
	out := map[types.Object]bool{}
	for _, u := range p.units() {
		for id, obj := range u.info.Uses {
			use, decl := p.fileOf(id.Pos()), p.fileOf(obj.Pos())
			if use != nil && decl != nil && !use.Test && use.Dir != decl.Dir {
				out[obj] = true
			}
		}
	}
	return out
}

//declscope:shared
type portSet map[*types.TypeName]bool

func (ports portSet) method(port *types.TypeName, name string) *types.Func {
	obj, _, _ := types.LookupFieldOrMethod(types.NewPointer(port.Type()), false, port.Pkg(), name)
	if fn, ok := obj.(*types.Func); ok {
		return fn
	}
	if iface, ok := port.Type().Underlying().(*types.Interface); ok {
		for i := 0; i < iface.NumMethods(); i++ {
			if iface.Method(i).Name() == name {
				return iface.Method(i)
			}
		}
	}
	return nil
}

//declscope:shared
func (ports portSet) owns(recv types.Type, method *types.Func) bool {
	recv = deref(recv)
	if named, ok := recv.(*types.Named); ok && ports[named.Origin().Obj()] {
		return true
	}
	for port := range ports {
		want := ports.method(port, method.Name())
		if want == nil {
			continue
		}
		if types.IsInterface(recv) {
			if types.Identical(want.Type(), method.Type()) {
				return true
			}
			continue
		}
		iface, ok := port.Type().Underlying().(*types.Interface)
		if ok && (types.Implements(recv, iface) || types.Implements(types.NewPointer(recv), iface)) {
			return true
		}
	}
	return false
}

//declscope:shared
func (p *Program) ownPorts(names []string) []string {
	// WHY: ほかのモジュールの木（見本・試験の木）にも設定の口を当てると、口が見つからず鳴る
	var out []string
	for _, name := range names {
		for _, f := range p.Files {
			if f.Module != nil && (strings.HasPrefix(name, f.Module.Path+"/") || strings.HasPrefix(name, f.Module.Path+".")) {
				out = append(out, name)
				break
			}
		}
	}
	return out
}

//declscope:shared
func (p *Program) resolvePortSet(names []string, rule, setting string) (portSet, []Violation) {
	ports := portSet{}
	var out []Violation
	for _, name := range p.ownPorts(names) {
		i := strings.LastIndex(name, ".")
		var obj types.Object
		if pkg := p.Packages[name[:max(i, 0)]]; pkg != nil && i > 0 {
			obj = pkg.Scope().Lookup(name[i+1:])
		}
		if tn, ok := obj.(*types.TypeName); ok {
			ports[tn] = true
			continue
		}
		out = append(out, Violation{Path: "rules.go", Line: 0, Rule: rule,
			Message: fmt.Sprintf("%s の %s が見つからない。%s", setting, name, fixOf(rule))})
	}
	return ports, out
}

//declscope:core

package main

import (
	"errors"
	"fmt"
	"go/ast"
	"go/build"
	"go/importer"
	"go/parser"
	"go/scanner"
	"go/token"
	"go/types"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

type Module struct {
	Path string
	Root string
}

type SourceFile struct {
	Path     string
	Abs      string
	AST      *ast.File
	Info     *types.Info
	Module   *Module
	Dir      string
	Layer    string
	Test     bool
	Included bool
}

type Program struct {
	Fset         *token.FileSet
	Files        []*SourceFile
	Packages     map[string]*types.Package
	Load         []Violation
	byAbs        map[string]*SourceFile
	foreign      map[string]bool
	foreignPaths map[string]bool
}

type pkgDir struct {
	path   string
	base   []*SourceFile
	tests  []*SourceFile
	xtests []*SourceFile
}

var skipDirs = map[string]bool{"testdata": true, "vendor": true, "node_modules": true}

var layerNames = map[string]bool{"domain": true, "application": true, "infrastructure": true, "interface": true}

var moduleLine = regexp.MustCompile(`(?m)^module\s+"?([^"\s]+)"?\s*$`)

//declscope:shared
func (m *Module) rel(importPath string) (string, bool) {
	if importPath == m.Path {
		return ".", true
	}
	if strings.HasPrefix(importPath, m.Path+"/") {
		return importPath[len(m.Path)+1:], true
	}
	return "", false
}

//declscope:shared
func layerOf(rel string) string {
	layer := ""
	for _, part := range strings.Split(rel, "/") {
		if layerNames[part] {
			layer = part
		}
	}
	return layer
}

//declscope:shared
func isStd(path string) bool {
	first := strings.SplitN(path, "/", 2)[0]
	if strings.Contains(first, ".") || path == "C" {
		return false
	}
	info, err := os.Stat(filepath.Join(build.Default.GOROOT, "src", filepath.FromSlash(path)))
	return err == nil && info.IsDir()
}

func (p *Program) fail(path string, line int, detail string) {
	p.Load = append(p.Load, Violation{Path: path, Line: line, Rule: loadRule, Message: detail + "。" + fixOf(loadRule)})
}

func collect(root string) ([]string, error) {
	var out []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := d.Name()
		if d.IsDir() {
			if path != root && (skipDirs[name] || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")) {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(name, ".go") {
			out = append(out, path)
		}
		return nil
	})
	return out, err
}

type moduleFinder map[string]*Module

func (mf moduleFinder) find(dir string) *Module {
	if m, ok := mf[dir]; ok {
		return m
	}
	var found *Module
	if data, err := os.ReadFile(filepath.Join(dir, "go.mod")); err == nil {
		if m := moduleLine.FindSubmatch(data); m != nil {
			found = &Module{Path: string(m[1]), Root: dir}
		}
	} else if parent := filepath.Dir(dir); parent != dir {
		found = mf.find(parent)
	}
	mf[dir] = found
	return found
}

func Load(root string) *Program {
	p := &Program{Fset: token.NewFileSet(), Packages: map[string]*types.Package{}, byAbs: map[string]*SourceFile{}, foreign: map[string]bool{}, foreignPaths: map[string]bool{}}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		p.fail(root, 0, "根を読めない: "+err.Error())
		return p
	}
	paths, err := collect(absRoot)
	if err != nil {
		p.fail(root, 0, "根を歩けない: "+err.Error())
		return p
	}
	sort.Strings(paths)
	modules := moduleFinder{}
	dirs := map[string]*pkgDir{}
	var order []string
	for _, abs := range paths {
		f := p.parse(absRoot, abs, modules)
		if f == nil || f.Module == nil {
			continue
		}
		dir := filepath.Dir(abs)
		ok, err := build.Default.MatchFile(dir, filepath.Base(abs))
		if err != nil {
			p.fail(f.Path, 1, "build の制約を読めない: "+err.Error())
			continue
		}
		// WHY: cgo なしで `import "C"` のファイルを型の確かめに入れると、`!cgo` の代わりと二重の宣言になる
		if ok && !build.Default.CgoEnabled && importsC(f.AST) {
			ok = false
		}
		f.Included = ok
		if !ok {
			continue
		}
		importPath := f.Module.Path
		if f.Dir != "." {
			importPath += "/" + f.Dir
		}
		d, ok := dirs[importPath]
		if !ok {
			d = &pkgDir{path: importPath}
			dirs[importPath] = d
			order = append(order, importPath)
		}
		name := f.AST.Name.Name
		switch {
		case !f.Test:
			d.base = append(d.base, f)
		case strings.HasSuffix(name, "_test"):
			d.xtests = append(d.xtests, f)
		default:
			d.tests = append(d.tests, f)
		}
	}
	l := &loader{prog: p, std: importer.ForCompiler(p.Fset, "source", nil), dirs: dirs, busy: map[string]bool{}}
	for _, path := range order {
		d := dirs[path]
		if len(d.base) > 0 {
			l.checkBase(d)
		}
		if len(d.tests) > 0 {
			l.check(path, append(append([]*SourceFile{}, d.base...), d.tests...), d.tests)
		}
		if len(d.xtests) > 0 {
			l.check(path+"_test", d.xtests, d.xtests)
		}
	}
	return p
}

func importsC(file *ast.File) bool {
	for _, spec := range file.Imports {
		if spec.Path.Value == `"C"` {
			return true
		}
	}
	return false
}

func (p *Program) parse(absRoot, abs string, modules moduleFinder) *SourceFile {
	rel, err := filepath.Rel(absRoot, abs)
	if err != nil {
		rel = abs
	}
	rel = filepath.ToSlash(rel)
	file, err := parser.ParseFile(p.Fset, abs, nil, parser.ParseComments)
	if err != nil {
		line := 0
		var list scanner.ErrorList
		if errors.As(err, &list) && len(list) > 0 {
			line = list[0].Pos.Line
		}
		p.fail(rel, line, "構文を読めない: "+err.Error())
		return nil
	}
	f := &SourceFile{Path: rel, Abs: abs, AST: file, Test: strings.HasSuffix(abs, "_test.go")}
	p.Files = append(p.Files, f)
	p.byAbs[abs] = f
	f.Module = modules.find(filepath.Dir(abs))
	if f.Module == nil {
		p.fail(rel, 1, "go.mod が見つからない")
		return f
	}
	dir, err := filepath.Rel(f.Module.Root, filepath.Dir(abs))
	if err != nil {
		p.fail(rel, 1, "モジュールの根からの場所を決められない: "+err.Error())
		f.Module = nil
		return f
	}
	f.Dir = filepath.ToSlash(dir)
	f.Layer = layerOf(f.Dir)
	return f
}

type loader struct {
	prog *Program
	std  types.Importer
	dirs map[string]*pkgDir
	busy map[string]bool
}

func (l *loader) Import(path string) (*types.Package, error) {
	if pkg, ok := l.prog.Packages[path]; ok {
		return pkg, nil
	}
	if d, ok := l.dirs[path]; ok && len(d.base) > 0 {
		if l.busy[path] {
			return nil, fmt.Errorf("import が循環している: %s", path)
		}
		return l.checkBase(d), nil
	}
	if isStd(path) {
		return l.std.Import(path)
	}
	pkg, err := stubPackage(path, l.std)
	if err == nil {
		l.prog.Packages[path] = pkg
		l.prog.foreignPaths[path] = true
		for _, name := range importNames(path) {
			l.prog.foreign[name] = true
		}
	}
	return pkg, err
}

func (l *loader) checkBase(d *pkgDir) *types.Package {
	if pkg, ok := l.prog.Packages[d.path]; ok {
		return pkg
	}
	l.busy[d.path] = true
	pkg := l.check(d.path, d.base, d.base)
	delete(l.busy, d.path)
	l.prog.Packages[d.path] = pkg
	return pkg
}

func (l *loader) check(path string, files, owned []*SourceFile) *types.Package {
	info := &types.Info{
		Types:      map[ast.Expr]types.TypeAndValue{},
		Defs:       map[*ast.Ident]types.Object{},
		Uses:       map[*ast.Ident]types.Object{},
		Selections: map[*ast.SelectorExpr]*types.Selection{},
	}
	conf := types.Config{Importer: l, Error: l.typeError}
	asts := make([]*ast.File, 0, len(files))
	for _, f := range files {
		asts = append(asts, f.AST)
	}
	pkg, _ := conf.Check(path, l.prog.Fset, asts, info) // WHY: 型の誤りは Error の受け口で全部 [load] に出している
	for _, f := range owned {
		f.Info = info
	}
	return pkg
}

func (l *loader) typeError(err error) {
	var te types.Error
	if !errors.As(err, &te) {
		l.prog.fail(".", 0, "型を決められない: "+err.Error())
		return
	}
	pos := l.prog.Fset.Position(te.Pos)
	path := pos.Filename
	src := l.prog.byAbs[pos.Filename]
	if src != nil {
		path = src.Path
	}
	if l.prog.isForeignName(te.Msg, src) {
		return
	}
	l.prog.fail(path, pos.Line, "型を決められない: "+te.Msg)
}

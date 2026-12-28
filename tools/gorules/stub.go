//declscope:core

package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"regexp"
	"strconv"
	"strings"
)

//declscope:shared
const errgroupPath = "golang.org/x/sync/errgroup"

const errgroupStub = `package errgroup

import "context"

type Group struct{}

func WithContext(ctx context.Context) (*Group, context.Context) { return nil, ctx }

func (g *Group) Go(f func() error) {}

func (g *Group) TryGo(f func() error) bool { return false }

func (g *Group) Wait() error { return nil }

func (g *Group) SetLimit(n int) {}
`

var versionSuffix = regexp.MustCompile(`^v[0-9]+$`)

func importNames(path string) []string {
	parts := strings.Split(path, "/")
	last := parts[len(parts)-1]
	if versionSuffix.MatchString(last) && len(parts) > 1 {
		last = parts[len(parts)-2]
	}
	return []string{last, strings.TrimPrefix(strings.TrimSuffix(last, "-go"), "go-")}
}

func stubPackage(path string, std types.Importer) (*types.Package, error) {
	if path != errgroupPath {
		pkg := types.NewPackage(path, importNames(path)[1])
		pkg.MarkComplete()
		return pkg, nil
	}
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "errgroup_stub.go", errgroupStub, 0)
	if err != nil {
		return nil, err
	}
	conf := types.Config{Importer: std}
	return conf.Check(path, fset, []*ast.File{file}, nil)
}

func (p *Program) isForeignName(msg string, f *SourceFile) bool {
	if f != nil && strings.HasSuffix(msg, " imported and not used") {
		return p.dotImported(f, strings.Trim(strings.TrimSuffix(msg, " imported and not used"), `"`))
	}
	rest, ok := strings.CutPrefix(msg, "undefined: ")
	if !ok {
		return false
	}
	name, _, _ := strings.Cut(rest, ".")
	return p.foreign[name] || (f != nil && p.foreignImport(f, name))
}

// WHY: 空の代用品は別名ごとに名前が変わるので、ファイルごとの import を見ないと未定義を許せない
func (p *Program) foreignImport(f *SourceFile, name string) bool {
	for _, spec := range f.AST.Imports {
		path, err := strconv.Unquote(spec.Path.Value)
		if err != nil || !p.foreignPaths[path] || spec.Name == nil {
			continue
		}
		if spec.Name.Name == "." || spec.Name.Name == name {
			return true
		}
	}
	return false
}

func (p *Program) dotImported(f *SourceFile, path string) bool {
	for _, spec := range f.AST.Imports {
		got, err := strconv.Unquote(spec.Path.Value)
		if err == nil && got == path && p.foreignPaths[got] && spec.Name != nil && spec.Name.Name == "." {
			return true
		}
	}
	return false
}

package archrule

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
)

//declscope:shared(test)
type checkedFile struct {
	rel  string
	dir  string
	file *ast.File
	fset *token.FileSet
}

//declscope:shared(test)
func (s checkedFile) at(pos token.Pos, format string, args ...any) Violation {
	return Violation{Path: s.rel, Line: s.fset.Position(pos).Line, Message: fmt.Sprintf(format, args...)}
}

//declscope:shared(test)
func checkedFiles(root string) ([]checkedFile, error) {
	fset := token.NewFileSet()
	var out []checkedFile
	for _, top := range ScannedDirs {
		base := filepath.Join(root, top)
		if _, err := os.Stat(base); os.IsNotExist(err) {
			continue
		}
		err := filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			name := d.Name()
			if d.IsDir() {
				if name == "testdata" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				return nil
			}
			rel, err := filepath.Rel(root, p)
			if err != nil {
				return err
			}
			rel = filepath.ToSlash(rel)
			full, err := parser.ParseFile(fset, p, nil, parser.SkipObjectResolution)
			if err != nil {
				return fmt.Errorf("%s を読めない: %w", rel, err)
			}
			out = append(out, checkedFile{rel: rel, dir: path.Dir(rel), file: full, fset: fset})
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

func check(root, module string, table map[string][]string) ([]Violation, error) {
	files, err := checkedFiles(root)
	if err != nil {
		return nil, err
	}
	var out []Violation
	for _, s := range files {
		from := layerOf(s.dir)
		names := map[string]string{}
		for _, spec := range s.file.Imports {
			p, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				return nil, fmt.Errorf("%s の import の字を読めない: %w", s.rel, err)
			}
			local := path.Base(p)
			if spec.Name != nil {
				local = spec.Name.Name
			}
			names[local] = p
			if p == module || strings.HasPrefix(p, module+"/") {
				target := strings.TrimPrefix(strings.TrimPrefix(p, module), "/")
				out = append(out, checkInside(s, spec, from, target, table)...)
				continue
			}
			out = append(out, checkStd(s, spec, from, p)...)
		}
		if from == "application" {
			out = append(out, checkSelectors(s, names)...)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Path != out[j].Path {
			return out[i].Path < out[j].Path
		}
		return out[i].Line < out[j].Line
	})
	return out, nil
}

func checkInside(s checkedFile, spec *ast.ImportSpec, from, target string, table map[string][]string) []Violation {
	within := func(rel, dir string) bool {
		return rel == dir || strings.HasPrefix(rel, dir+"/")
	}
	var out []Violation
	to := layerOf(target)
	if from != "" && !slices.Contains(table[from], to) {
		out = append(out, s.at(spec.Pos(), "%s のファイルが %s の %s を参照している。参照してよいのは %s だけ（%s の AllowedImports）",
			from, layerName(to), target, strings.Join(table[from], "・"), LayerTableFile))
	}
	for dir, sealed := range SealedDirs {
		for _, other := range sealed {
			if within(s.dir, dir) && within(target, other) {
				out = append(out, s.at(spec.Pos(), "%s の %s が %s を参照している。%s は %s を参照しない（SealedDirs）", dir, s.rel, target, dir, other))
			}
		}
	}
	if within(s.dir, HarnessDir) && within(target, RunnerDir) {
		out = append(out, s.at(spec.Pos(), "エンジンの %s がランナーの %s を参照している", s.rel, target))
	}
	if within(s.dir, RunnerDir) && within(target, HarnessDir) {
		out = append(out, s.at(spec.Pos(), "ランナーの %s が改名前のエンジンの %s を参照している。ランナーはエンジンを口（EnginePort）で使う", s.rel, target))
	}
	if within(s.dir, RunnerDir) && within(target, EngineDir) && !slices.ContainsFunc(RunnerMayUseEngine[from], func(dir string) bool { return within(target, dir) }) {
		out = append(out, s.at(spec.Pos(), "ランナーの %s がエンジンの %s を参照している。参照してよいのは RunnerMayUseEngine の表の物だけ（application はエンジンの application、domain はステップの表）", s.rel, target))
	}
	return out
}

func checkStd(s checkedFile, spec *ast.ImportSpec, from, p string) []Violation {
	switch from {
	case "domain":
		if !slices.Contains(DomainStdAllowed, p) {
			return []Violation{s.at(spec.Pos(), "domain のファイルが標準の %s を使っている。domain で使ってよいのは %s だけ", p, strings.Join(DomainStdAllowed, "・"))}
		}
	case "application":
		if slices.Contains(ApplicationStdForbidden, p) {
			return []Violation{s.at(spec.Pos(), "application のファイルが標準の %s を使っている。時計・引数・標準入出力・プロセス・一時ファイル・アーカイブ・ソケットは application の口の外（infrastructure）に置く", p)}
		}
		if spec.Name != nil && spec.Name.Name == "." {
			if _, guarded := ApplicationSelectorForbidden[p]; guarded {
				return []Violation{s.at(spec.Pos(), "application のファイルが %s を . で import している。名前つきで import する", p)}
			}
		}
	}
	return nil
}

func checkSelectors(s checkedFile, names map[string]string) []Violation {
	var out []Violation
	ast.Inspect(s.file, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		id, ok := sel.X.(*ast.Ident)
		if !ok {
			return true
		}
		p, imported := names[id.Name]
		if !imported {
			return true
		}
		if slices.Contains(ApplicationSelectorForbidden[p], sel.Sel.Name) {
			out = append(out, s.at(sel.Pos(), "application のファイルが %s.%s を使っている。引数・標準入出力・プロセスの終了・一時ファイルは application の口の外（interface・infrastructure）に置く", p, sel.Sel.Name))
		}
		return true
	})
	return out
}

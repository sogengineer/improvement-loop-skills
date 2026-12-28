package archrule

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
)

//declscope:shared(test)
func layerTable(root string) (map[string][]string, error) {
	file := filepath.Join(root, filepath.FromSlash(LayerTableFile))
	f, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
	if err != nil {
		return nil, fmt.Errorf("層の向きの表 %s を読めない: %w", LayerTableFile, err)
	}
	for _, decl := range f.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.VAR {
			continue
		}
		for _, spec := range gen.Specs {
			vs, ok := spec.(*ast.ValueSpec)
			if !ok || len(vs.Names) != 1 || vs.Names[0].Name != "AllowedImports" || len(vs.Values) != 1 {
				continue
			}
			return readLayerTable(vs.Values[0])
		}
	}
	return nil, fmt.Errorf("%s に AllowedImports が無い", LayerTableFile)
}

func readLayerTable(expr ast.Expr) (map[string][]string, error) {
	lit, ok := expr.(*ast.CompositeLit)
	if !ok {
		return nil, fmt.Errorf("AllowedImports が字の表でない")
	}
	table := map[string][]string{}
	for _, elt := range lit.Elts {
		kv, ok := elt.(*ast.KeyValueExpr)
		if !ok {
			return nil, fmt.Errorf("AllowedImports の行が キー: 値 の形でない")
		}
		from, err := layerTableString(kv.Key)
		if err != nil {
			return nil, err
		}
		list, ok := kv.Value.(*ast.CompositeLit)
		if !ok {
			return nil, fmt.Errorf("AllowedImports の %s の値が字の並びでない", from)
		}
		table[from] = []string{}
		for _, e := range list.Elts {
			to, err := layerTableString(e)
			if err != nil {
				return nil, err
			}
			table[from] = append(table[from], to)
		}
	}
	return table, nil
}

func layerTableString(expr ast.Expr) (string, error) {
	lit, ok := expr.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", fmt.Errorf("AllowedImports に字でない項目がある")
	}
	return strconv.Unquote(lit.Value)
}

//declscope:shared
func layerOf(rel string) string {
	layer := ""
	for _, part := range strings.Split(rel, "/") {
		for _, l := range Layers {
			if part == l {
				layer = l
			}
		}
	}
	return layer
}

//declscope:shared
func layerName(layer string) string {
	if layer == "" {
		return "層なし"
	}
	return layer
}

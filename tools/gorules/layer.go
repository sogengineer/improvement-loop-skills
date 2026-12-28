package main

import (
	"fmt"
	"strconv"
)

//declscope:shared
func layerName(layer string) string {
	if layer == "" {
		return "層なし"
	}
	return layer
}

func layerAllows(from, to string) bool {
	if from == "" {
		return true
	}
	for _, layer := range AllowedImports[from] {
		if layer == to {
			return true
		}
	}
	return false
}

//declscope:shared
func checkLayerImports(p *Program, _ Config) []Violation {
	var out []Violation
	for _, f := range p.Files {
		if f.Module == nil {
			continue
		}
		for _, spec := range f.AST.Imports {
			path, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				continue
			}
			rel, ok := f.Module.rel(path)
			if !ok {
				continue
			}
			if to := layerOf(rel); !layerAllows(f.Layer, to) {
				out = append(out, p.report(f, spec.Pos(), "layer-imports",
					fmt.Sprintf("%s のパッケージが %s の %s を import している", layerName(f.Layer), layerName(to), path)))
			}
		}
	}
	return out
}

package main

import (
	"fmt"
	"go/ast"
	"strings"
)

var typeSuffixes = []string{"Data", "Info", "DTO", "Dto", "Model", "Impl", "Manager"}

//declscope:shared
func checkTypeSuffix(p *Program, cfg Config) []Violation {
	var out []Violation
	for _, f := range p.Files {
		if f.Test || !inLayers(f, "domain", "application") {
			continue
		}
		ast.Inspect(f.AST, func(n ast.Node) bool {
			ts, ok := n.(*ast.TypeSpec)
			if !ok || inSet(cfg.TypeSuffixAllow, ts.Name.Name) {
				return true
			}
			for _, suffix := range typeSuffixes {
				if strings.HasSuffix(ts.Name.Name, suffix) && len(ts.Name.Name) > len(suffix) {
					out = append(out, p.report(f, ts.Pos(), "type-suffix", fmt.Sprintf("型の名 %s が %s で終わっている", ts.Name.Name, suffix)))
					break
				}
			}
			return true
		})
	}
	return out
}

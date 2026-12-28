package main

import (
	"path/filepath"
	"strconv"
	"strings"
)

// WHY: フックがコマンドを名前の字で起こすと、無い名前も型検査を通り、起こせないと黙って許しうる
//
//declscope:shared
func checkHookNoExec(p *Program, _ Config) []Violation {
	var out []Violation
	for _, f := range p.Files {
		if f.Test || !strings.Contains("/"+filepath.ToSlash(f.Path), "/internal/hooks/") {
			continue
		}
		for _, spec := range f.AST.Imports {
			if path, err := strconv.Unquote(spec.Path.Value); err == nil && path == "os/exec" {
				out = append(out, p.report(f, spec.Pos(), "hook-no-exec", "フックが os/exec を import している"))
			}
		}
	}
	return out
}

package main

import (
	"fmt"
	"go/ast"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

//declscope:shared
const depguardFile = ".golangci.yml"

const depguardGostd = "$gostd"

// WHY: 一覧を1つにまとめて読むと、アプリだけに許すライブラリが本体でも通る
const (
	depguardMain    = "main"
	depguardDesktop = "desktop"
	depguardAppDir  = "apps/desktop/"
)

func depguardIndent(line string) int {
	return len(line) - len(strings.TrimLeft(line, " "))
}

func depguardItem(line string) string {
	item := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "-"))
	if i := strings.Index(item, " #"); i >= 0 {
		item = strings.TrimSpace(item[:i])
	}
	return strings.Trim(item, `"'`)
}

// WHY: gorules は標準ライブラリだけで作るので、YAML の読み手を入れず allow の項目の行だけを読む
func parseDepguardAllow(text string) (map[string][]string, error) {
	lines := strings.Split(text, "\n")
	out := map[string][]string{}
	inDepguard, depIndent, allowIndent := false, 0, -1
	rulesIndent, nameIndent, rule := -1, -1, ""
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		indent := depguardIndent(line)
		if inDepguard && indent <= depIndent {
			inDepguard, allowIndent, rulesIndent = false, -1, -1
		}
		if inDepguard && rulesIndent >= 0 && indent > rulesIndent && (nameIndent < 0 || indent == nameIndent) {
			nameIndent, rule = indent, strings.TrimSuffix(trimmed, ":")
		}
		switch {
		case !inDepguard && trimmed == "depguard:":
			inDepguard, depIndent = true, indent
		case inDepguard && trimmed == "rules:":
			rulesIndent, nameIndent = indent, -1
		case inDepguard && trimmed == "allow:":
			allowIndent = indent
		case inDepguard && allowIndent >= 0 && indent > allowIndent && strings.HasPrefix(trimmed, "-"):
			out[rule] = append(out[rule], depguardItem(line))
		case inDepguard && allowIndent >= 0 && indent <= allowIndent:
			allowIndent = -1
		}
	}
	if len(out[depguardMain]) == 0 {
		return nil, fmt.Errorf("%s に depguard の %s の allow の一覧が無い", depguardFile, depguardMain)
	}
	for _, list := range out {
		for _, entry := range list {
			if entry != depguardGostd && !strings.HasSuffix(entry, "$") && !strings.HasSuffix(entry, "/") {
				return nil, fmt.Errorf("allow の %q は前方一致で隣の名前も通すので、末尾に $（その名だけ）か /（その下だけ）を付ける", entry)
			}
		}
	}
	return out, nil
}

//declscope:shared
func loadDepguardAllow(root string) (map[string][]string, error) {
	data, err := os.ReadFile(filepath.Join(root, depguardFile))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%s を読めない: %w", depguardFile, err)
	}
	return parseDepguardAllow(string(data))
}

func depguardAllows(list []string, path string) bool {
	for _, entry := range list {
		switch {
		case entry == depguardGostd:
			if isStd(path) {
				return true
			}
		case strings.HasSuffix(entry, "$"):
			if path == strings.TrimSuffix(entry, "$") {
				return true
			}
		case strings.HasPrefix(path, entry):
			return true
		}
	}
	return false
}

// WHY: depguard は build の制約で外れるファイルや生成物を読まないので、全ファイルの import をここで照らす
//
//declscope:shared
func checkDepguardAllow(p *Program, cfg Config) []Violation {
	if cfg.AllowedDeps == nil {
		return nil
	}
	var out []Violation
	for _, f := range p.Files {
		if f.Module == nil {
			continue
		}
		allowed := cfg.AllowedDeps[depguardMain]
		if strings.HasPrefix(f.Path, depguardAppDir) {
			allowed = cfg.AllowedDeps[depguardDesktop]
		}
		ast.Inspect(f.AST, func(n ast.Node) bool {
			spec, ok := n.(*ast.ImportSpec)
			if !ok {
				return true
			}
			path, err := strconv.Unquote(spec.Path.Value)
			if err != nil || path == "C" {
				return true
			}
			if _, inside := f.Module.rel(path); inside || depguardAllows(allowed, path) {
				return true
			}
			out = append(out, p.report(f, spec.Pos(), "dep-allowlist", "許す一覧に無い依存 "+path+" を import している"))
			return true
		})
	}
	return out
}

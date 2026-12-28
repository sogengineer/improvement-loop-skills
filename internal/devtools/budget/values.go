//declscope:core

package budget

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
	"time"
)

const (
	quarantinePath = "tools/flaky-quarantine.json"
	hoursPerDay    = 24
)

func countValues(env Env, it Item) (reading, error) {
	files, err := walk(env, it.In, isProductionGo)
	if err != nil {
		return reading{}, err
	}
	total := 0
	for _, f := range files {
		text, err := read(env.FS, f)
		if err != nil {
			return reading{}, err
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), f, text, parser.SkipObjectResolution)
		if err != nil {
			return reading{}, fmt.Errorf("%s を読めない: %w", f, err)
		}
		total += constsOf(parsed, it.Of)
	}
	return reading{Value: total, Detail: it.Of}, nil
}

func constsOf(file *ast.File, typeName string) int {
	n := 0
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.CONST {
			continue
		}
		current := ""
		for _, spec := range gen.Specs {
			vs := spec.(*ast.ValueSpec) // WHY: const の宣言の中身は ValueSpec だけ
			if id, ok := vs.Type.(*ast.Ident); ok {
				current = id.Name
			} else if vs.Type != nil || len(vs.Values) > 0 {
				current = ""
			}
			if current == typeName {
				n += len(vs.Names)
			}
		}
	}
	return n
}

func countRequires(env Env, it Item) (reading, error) {
	total := 0
	for _, rel := range it.In {
		text, err := read(env.FS, rel)
		if err != nil {
			return reading{}, err
		}
		inBlock := false
		for _, raw := range strings.Split(text, "\n") {
			line := strings.TrimSpace(raw)
			switch {
			case line == "require (":
				inBlock = true
			case inBlock && line == ")":
				inBlock = false
			case strings.Contains(line, "// indirect"):
			case inBlock && line != "" && !strings.HasPrefix(line, "//"):
				total++
			case strings.HasPrefix(line, "require ") && !strings.HasSuffix(line, "("):
				total++
			}
		}
	}
	return reading{Value: total}, nil
}

type quarantineEntry struct {
	Test  string `json:"test"`
	Since string `json:"since"`
}

func countQuarantine(env Env, it Item) (reading, error) {
	text, err := read(env.FS, quarantinePath)
	if err != nil {
		return reading{}, err
	}
	var rec struct {
		Entries []quarantineEntry `json:"entries"`
	}
	if err := json.Unmarshal([]byte(text), &rec); err != nil {
		return reading{}, fmt.Errorf("%s を読めない: %w", quarantinePath, err)
	}
	old := 0
	for _, e := range rec.Entries {
		since, err := time.Parse("2006-01-02", e.Since)
		if err != nil || env.Today.Sub(since) > time.Duration(it.Days)*hoursPerDay*time.Hour {
			old++
		}
	}
	if old > 0 {
		return reading{Value: len(rec.Entries), Over: true, Detail: fmt.Sprintf("%d 件が %d 日を過ぎた（または日付を読めない）", old, it.Days)}, nil
	}
	return reading{Value: len(rec.Entries)}, nil
}

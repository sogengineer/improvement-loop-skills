package main

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"unicode"
)

//declscope:shared
const glossaryFile = "tools/glossary/terms.json"

//declscope:shared
type glossaryEntry struct {
	Term    string
	English string
}

type glossaryData struct {
	Terms []struct {
		Term    string   `json:"term"`
		English string   `json:"english"`
		Ban     []string `json:"ban"`
	} `json:"terms"`
}

//declscope:shared
func loadGlossary(root string) (map[string]glossaryEntry, error) {
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(glossaryFile)))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%s を読めない: %w", glossaryFile, err)
	}
	var g glossaryData
	if err := json.Unmarshal(data, &g); err != nil {
		return nil, fmt.Errorf("%s を JSON として読めない: %w", glossaryFile, err)
	}
	out := map[string]glossaryEntry{}
	for _, t := range g.Terms {
		for _, w := range t.Ban {
			out[w] = glossaryEntry{Term: t.Term, English: t.English}
		}
	}
	return out, nil
}

var glossaryTagKinds = []string{"json", "yaml"}

func glossaryTagKey(tag *ast.BasicLit, kind string) string {
	raw, err := strconv.Unquote(tag.Value)
	if err != nil {
		return ""
	}
	name, _, _ := strings.Cut(reflect.StructTag(raw).Get(kind), ",")
	return name
}

// WHY: - . と数字で切らないと、stage-card や Stage2 の中の古い語がすり抜ける
func glossaryWords(name string) []string {
	var out []string
	for _, w := range words(strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return r
		}
		return '_'
	}, name)) {
		start := 0
		runes := []rune(w)
		for i := 1; i <= len(runes); i++ {
			if i == len(runes) || unicode.IsDigit(runes[i]) != unicode.IsDigit(runes[i-1]) {
				out = append(out, string(runes[start:i]))
				start = i
			}
		}
	}
	return out
}

func (p *Program) glossaryHit(cfg Config, f *SourceFile, pos token.Pos, name, kind string) []Violation {
	var out []Violation
	for _, w := range glossaryWords(name) {
		if b, ok := cfg.Glossary[w]; ok {
			out = append(out, p.report(f, pos, "glossary-names",
				kind+" "+name+" の語 "+w+" は古い言い方（用語集: "+b.Term+" は "+b.English+"）"))
		}
	}
	return out
}

func glossaryIdents(file *ast.File) []*ast.Ident {
	out := []*ast.Ident{file.Name}
	ast.Inspect(file, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FuncDecl:
			out = append(out, x.Name)
		case *ast.TypeSpec:
			out = append(out, x.Name)
		case *ast.ValueSpec:
			out = append(out, x.Names...)
		case *ast.Field:
			out = append(out, x.Names...)
		case *ast.LabeledStmt:
			out = append(out, x.Label)
		case *ast.ImportSpec:
			if x.Name != nil {
				out = append(out, x.Name)
			}
		case *ast.RangeStmt:
			for _, e := range []ast.Expr{x.Key, x.Value} {
				if id, ok := e.(*ast.Ident); ok {
					out = append(out, id)
				}
			}
		case *ast.AssignStmt:
			for _, lhs := range x.Lhs {
				if id, ok := lhs.(*ast.Ident); ok {
					out = append(out, id)
				}
			}
		}
		return true
	})
	return out
}

// WHY: 文字列で書いた map のキーまで止めて直させると、保存済みの記録の形との互換が崩れる
//
//declscope:shared
func checkGlossaryNames(p *Program, cfg Config) []Violation {
	var out []Violation
	for _, f := range p.Files {
		for _, id := range glossaryIdents(f.AST) {
			if id.Name != "_" && id.Name != "." {
				out = append(out, p.glossaryHit(cfg, f, id.Pos(), id.Name, "識別子")...)
			}
		}
		ast.Inspect(f.AST, func(n ast.Node) bool {
			if field, ok := n.(*ast.Field); ok && field.Tag != nil {
				for _, kind := range glossaryTagKinds {
					if key := glossaryTagKey(field.Tag, kind); key != "" && key != "-" {
						out = append(out, p.glossaryHit(cfg, f, field.Tag.Pos(), key, kind+" のタグのキー")...)
					}
				}
			}
			return true
		})
	}
	return out
}

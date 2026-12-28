//declscope:core

package main

import (
	"flag"
	"fmt"
	"io"
	"os"
)

func Lint(root string, cfg Config) []Violation {
	return childLint(root, cfg)
}

//declscope:shared
func lintProgram(p *Program, root string, cfg Config) []Violation {
	if cfg.Glossary == nil {
		glossary, err := loadGlossary(root)
		if err != nil {
			p.fail(glossaryFile, 0, err.Error())
		}
		cfg.Glossary = glossary
	}
	if cfg.AllowedDeps == nil {
		deps, err := loadDepguardAllow(root)
		if err != nil {
			p.fail(depguardFile, 0, err.Error())
		}
		cfg.AllowedDeps = deps
	}
	out := append([]Violation{}, p.Load...)
	allowed := map[string]map[int]map[string]bool{}
	for _, f := range p.Files {
		allowed[f.Path] = p.nolintAllowed(f, cfg)
	}
	for _, r := range Rules {
		for _, v := range r.Check(p, cfg) {
			if !allowed[v.Path][v.Line][v.Rule] {
				out = append(out, v)
			}
		}
	}
	return out
}

func run(args []string, w io.Writer) int {
	flags := flag.NewFlagSet("gorules", flag.ContinueOnError)
	flags.SetOutput(w)
	root := flags.String("root", "../..", "リポジトリの根")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	violations := Lint(*root, DefaultConfig())
	for _, v := range violations {
		if _, err := fmt.Fprintln(w, v.String()); err != nil {
			return 2
		}
	}
	if len(violations) == 0 {
		return 0
	}
	if _, err := fmt.Fprintf(w, "Go の lint: 違反 %d 件\n", len(violations)); err != nil {
		return 2
	}
	return 1
}

func main() {
	if os.Getenv(childEnv) == "1" {
		os.Exit(runChild(os.Stdin, os.Stdout))
	}
	os.Exit(run(os.Args[1:], os.Stderr))
}

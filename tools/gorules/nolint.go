//declscope:core

package main

import (
	"os"
	"regexp"
	"strings"
	"unicode"
)

var (
	nolintComment = regexp.MustCompile(`^//nolint(?::(\S*))?(.*)$`)
	nolintReason  = regexp.MustCompile(`^ // WHY:(.*)$`)
	placeholder   = regexp.MustCompile(`^<[^<>]*>$`)
)

//declscope:shared
func hasReason(text string) bool {
	text = strings.TrimSpace(text)
	if placeholder.MatchString(text) {
		return false
	}
	for _, r := range text {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return true
		}
	}
	return false
}

//declscope:shared
func parseNolint(text string) ([]string, bool) {
	m := nolintComment.FindStringSubmatch(text)
	var names []string
	for _, name := range strings.Split(m[1], ",") {
		if name != "" {
			names = append(names, name)
		}
	}
	reason := nolintReason.FindStringSubmatch(m[2])
	return names, reason != nil && hasReason(reason[1])
}

func (p *Program) nolintAllowed(f *SourceFile, cfg Config) map[int]map[string]bool {
	allowed := map[int]map[string]bool{}
	used := map[string]int{}
	budget := cfg.NolintBudget[f.Path]
	src, err := os.ReadFile(f.Abs)
	if err != nil {
		return allowed
	}
	for _, group := range f.AST.Comments {
		for _, c := range group.List {
			if !strings.HasPrefix(c.Text, "//nolint") {
				continue
			}
			names, reasoned := parseNolint(c.Text)
			if !reasoned {
				continue
			}
			pos := p.Fset.Position(c.Slash)
			lines := []int{pos.Line}
			if strings.TrimSpace(string(src[pos.Offset-pos.Column+1:pos.Offset])) == "" {
				lines = append(lines, pos.Line+1)
			}
			for _, name := range names {
				used[name]++
				if used[name] > budget[name] || name == "comment-why" || name == "comment-no-refs" || name == loadRule {
					continue
				}
				for _, line := range lines {
					if allowed[line] == nil {
						allowed[line] = map[string]bool{}
					}
					allowed[line][name] = true
				}
			}
		}
	}
	return allowed
}

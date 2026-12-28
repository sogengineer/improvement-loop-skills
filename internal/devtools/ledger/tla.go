//declscope:core

package ledger

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

var (
	blockComment = regexp.MustCompile(`(?s)\(\*.*?\*\)`)
	lineComment  = regexp.MustCompile(`\\\*[^\n]*`)
	tlaStart     = regexp.MustCompile(`^[ \t]*([A-Za-z_]\w*)[ \t]*(?:\([^)]*\))?[ \t]*==(.*)$`)
	tlaBreak     = regexp.MustCompile(`^[ \t]*(?:VARIABLES?|CONSTANTS?|EXTENDS|INSTANCE|ASSUME|THEOREM|LOCAL|-{4,}|={4,})`)
	deadlockOff  = regexp.MustCompile(`CHECK_DEADLOCK\s+FALSE`)
	cfgWords     = strings.Fields(`INIT NEXT SPECIFICATION INVARIANT INVARIANTS PROPERTY PROPERTIES CONSTANT CONSTANTS CONSTRAINT CONSTRAINTS ACTION_CONSTRAINT ACTION_CONSTRAINTS SYMMETRY VIEW ALIAS POSTCONDITION CHECK_DEADLOCK`)
	cfgChecked   = []string{"INVARIANT", "INVARIANTS", "PROPERTY", "PROPERTIES"}
)

func stripTLAComments(s string) string {
	for {
		cut := blockComment.ReplaceAllString(s, "")
		if cut == s {
			break
		}
		s = cut
	}
	return lineComment.ReplaceAllString(s, "")
}

func cfgProperties(cfg string) map[string]bool {
	found := map[string]bool{}
	keyword := ""
	for _, tok := range strings.Fields(stripTLAComments(cfg)) {
		if inList(cfgWords, tok) {
			keyword = tok
		} else if inList(cfgChecked, keyword) {
			found[tok] = true
		}
	}
	return found
}

type tlaDef struct{ name, body string }

func tlaDefinitions(src string) map[tlaDef]int {
	found := map[tlaDef]int{}
	name, open := "", false
	var body []string
	closeDef := func() {
		if open {
			found[tlaDef{name, strings.Join(strings.Fields(strings.Join(body, " ")), " ")}]++
		}
	}
	for _, line := range strings.Split(stripTLAComments(src), "\n") {
		if m := tlaStart.FindStringSubmatch(line); m != nil {
			closeDef()
			name, open, body = m[1], true, []string{m[2]}
		} else if tlaBreak.MatchString(line) {
			closeDef()
			open, body = false, nil
		} else if open {
			body = append(body, line)
		}
	}
	closeDef()
	return found
}

func g6TLA(rows []row, root string, g Git, mb string) []string {
	var problems []string
	for _, r := range rows {
		test, ok := str(r.rec["test"])
		if kind, _ := str(r.rec["kind"]); kind != "tla" || !ok || !strings.Contains(test, "::") {
			continue
		}
		cfgPath, name, _ := strings.Cut(test, "::")
		tlaPath := strings.TrimSuffix(cfgPath, ".cfg")
		if strings.HasSuffix(cfgPath, ".cfg") {
			tlaPath += ".tla"
		}
		cfg, okCfg := readText(root, cfgPath)
		tla, okTLA := readText(root, tlaPath)
		label := pyText(r.rec["id"])
		if !okCfg || !okTLA {
			problems = append(problems, fmt.Sprintf("G6 %s: %s とその .tla のどちらかが無い", label, cfgPath))
			continue
		}
		if !cfgProperties(cfg)[name] {
			problems = append(problems, fmt.Sprintf("G6 %s: %s に性質 %s の名が無い（INVARIANT・PROPERTY の行に書く）", label, cfgPath, name))
		}
		if !regexp.MustCompile(`(?m)^\s*` + regexp.QuoteMeta(name) + `\s*(\([^)]*\))?\s*==`).MatchString(stripTLAComments(tla)) {
			problems = append(problems, fmt.Sprintf("G6 %s: .tla のコメントを除いた本文に %s の定義が無い", label, name))
		}
		if deadlockOff.MatchString(lineComment.ReplaceAllString(cfg, "")) {
			problems = append(problems, fmt.Sprintf("G6 %s: %s が行き止まりの検査を切っている（CHECK_DEADLOCK FALSE）", label, cfgPath))
		}
		if mb != "" {
			problems = append(problems, baseTLA(g, mb, label, tlaPath, tla)...)
		}
	}
	return problems
}

func baseTLA(g Git, mb, label, tlaPath, tla string) []string {
	old, present, found := g.showBase(mb, tlaPath)
	var problems []string
	for _, p := range found {
		problems = append(problems, strings.Replace(p, "G2", "G6 "+label, 1))
	}
	if !present {
		return problems
	}
	now := tlaDefinitions(tla)
	var changed []tlaDef
	for d, n := range tlaDefinitions(old) {
		if n > now[d] {
			changed = append(changed, d)
		}
	}
	sort.Slice(changed, func(i, j int) bool {
		if changed[i].name != changed[j].name {
			return changed[i].name < changed[j].name
		}
		return changed[i].body < changed[j].body
	})
	for _, d := range changed {
		problems = append(problems, fmt.Sprintf("G6 %s: %s の定義 %s が base と字が違う（本文の変更・削除）", label, tlaPath, d.name))
	}
	return problems
}

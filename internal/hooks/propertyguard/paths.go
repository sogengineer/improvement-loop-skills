//declscope:core

package propertyguard

import (
	"os"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/sogengineer/improvement-loop-skills/internal/hooks/hookio"
)

func setOf(items ...string) map[string]bool {
	m := map[string]bool{}
	for _, it := range items {
		m[it] = true
	}
	return m
}

func buildKinds() []kindPattern {
	quoted := make([]string, len(fullRels))
	for i, rel := range fullRels {
		quoted[i] = regexp.QuoteMeta(rel)
	}
	bodies := [][2]string{{"full", strings.Join(quoted, "|")}, {"plan", regexp.QuoteMeta(planRel)},
		{"ledger", `tools/property-ledger/[^/]+\.json`}, {"test", testRel}, {"cfg", cfgRel}, {"tla", tlaRel}}
	out := make([]kindPattern, len(bodies))
	for i, b := range bodies {
		out[i] = kindPattern{name: b[0],
			rooted:   regexp.MustCompile(`^(?:` + b[1] + `)\n?$`),
			unrooted: regexp.MustCompile(`(?:^|/)(?:` + b[1] + `)\n?$`)}
	}
	return out
}

func ledgerOther(form string, rooted bool) bool {
	for i := 0; ; {
		j := strings.Index(form[i:], ledgerPrefix)
		if j < 0 {
			return false
		}
		at := i + j
		if (at == 0 || (!rooted && form[at-1] == '/')) && !strings.HasPrefix(form[at+len(ledgerPrefix):], "mutants/") {
			return true
		}
		if rooted {
			return false
		}
		i = at + 1
	}
}

func textPattern(s string) bool {
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		if (r == 't' || r == 'p' || r == 'r' || r == 'c') && nameAt.MatchString(s[i:]) {
			prev, _ := utf8.DecodeLastRuneInString(s[:i])
			if i == 0 || (!hookio.IsWord(prev) && prev != '.' && prev != '-') {
				return true
			}
		}
		i += size
	}
	return hasLedgerDir(s) || hookFilesText.MatchString(s) || tlaDirText.MatchString(s)
}

func hasLedgerDir(s string) bool {
	for i := 0; ; {
		j := strings.Index(s[i:], ledgerPrefix)
		if j < 0 {
			return false
		}
		at := i + j
		if !strings.HasPrefix(s[at+len(ledgerPrefix):], "mutants/") {
			return true
		}
		i = at + 1
	}
}

func hasMarker(text string) bool {
	lowered := hookio.Lower(text)
	if textPattern(lowered) {
		return true
	}
	for _, m := range extraMarkers {
		if strings.Contains(lowered, m) {
			return true
		}
	}
	// WHY: 目印を手で並べると、守るファイルの表に足したファイルを Bash の字の判定が見落とすので、表から引く
	for _, rel := range fullRels {
		if strings.Contains(lowered, hookio.Basename(hookio.Dirname(rel))+"/"+hookio.Basename(rel)) {
			return true
		}
	}
	return false
}

func normalize(path string) string {
	return hookio.Lower(hookio.Normpath(strings.ReplaceAll(path, "\\", "/")))
}

func addUnique(list []string, item string) []string {
	for _, x := range list {
		if x == item {
			return list
		}
	}
	return append(list, item)
}

func candidates(path, cwd string) ([]string, error) {
	absolute := path
	if !hookio.IsAbs(path) {
		if cwd == "" {
			wd, err := hookio.Getwd()
			if err != nil {
				return nil, err
			}
			cwd = wd
		}
		absolute = hookio.Join(cwd, path)
	}
	real, err := hookio.Realpath(absolute)
	if err != nil {
		return nil, err
	}
	return addUnique([]string{normalize(absolute)}, normalize(real)), nil
}

func repoRoot(path string) (string, bool, error) {
	abs, err := hookio.Abspath(path)
	if err != nil {
		return "", false, err
	}
	current := hookio.Dirname(abs)
	for {
		if hookio.Exists(hookio.Join(current, ".git")) {
			return current, true, nil
		}
		parent := hookio.Dirname(current)
		if parent == current {
			return "", false, nil
		}
		current = parent
	}
}

func walkTests(node any, found map[string]bool) {
	switch x := node.(type) {
	case map[string]any:
		if v, ok := x["test"].(string); ok {
			found[strings.SplitN(v, "::", 2)[0]] = true
		}
		for _, child := range x {
			walkTests(child, found)
		}
	case []any:
		for _, child := range x {
			walkTests(child, found)
		}
	}
}

func ledgerTests(root string, hasRoot bool) (map[string]bool, bool, error) {
	found := map[string]bool{}
	if !hasRoot {
		return found, true, nil
	}
	dir := hookio.Join(root, "tools", "property-ledger")
	if !hookio.IsDir(dir) {
		return found, true, nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, false, hookio.Fail("台帳のフォルダを読めない: %v", err)
	}
	for _, e := range entries {
		full := hookio.Join(dir, e.Name())
		if !strings.HasSuffix(e.Name(), ".json") || !hookio.IsFile(full) {
			continue
		}
		text, err := os.ReadFile(full)
		if err != nil {
			return nil, false, nil
		}
		v, ok := hookio.Load(text)
		if !ok {
			return nil, false, nil
		}
		walkTests(v, found)
	}
	normalized := map[string]bool{}
	for item := range found {
		normalized[normalize(item)] = true
	}
	return normalized, true, nil
}

func relatives(forms []string, root string, hasRoot bool) ([]string, error) {
	if !hasRoot {
		return nil, nil
	}
	real, err := hookio.Realpath(root)
	if err != nil {
		return nil, err
	}
	bases := addUnique([]string{normalize(root)}, normalize(real))
	var found []string
	for _, form := range forms {
		for _, base := range bases {
			if form == base || strings.HasPrefix(form, base+"/") {
				rel, err := hookio.Relpath(form, base)
				if err != nil {
					return nil, err
				}
				found = append(found, rel)
				break
			}
		}
	}
	return found, nil
}

func classify(path, cwd string) (string, error) {
	forms, err := candidates(path, cwd)
	if err != nil {
		return "", err
	}
	probe := path
	if cwd != "" && !hookio.IsAbs(path) {
		probe = hookio.Join(cwd, path)
	}
	root, hasRoot, err := repoRoot(probe)
	if err != nil {
		return "", err
	}
	rels, err := relatives(forms, root, hasRoot)
	if err != nil {
		return "", err
	}
	rooted := len(rels) > 0
	scan := forms
	if rooted {
		scan = rels
	}
	kinds := map[string]bool{}
	for _, form := range scan {
		if settingsFile.MatchString(form) || installedHook.MatchString(form) {
			kinds["full"] = true
		}
		guardedByLedgerOrFull := false
		for _, k := range kindPatterns {
			re := k.unrooted
			if rooted {
				re = k.rooted
			}
			if re.MatchString(form) {
				kinds[k.name] = true
				if k.name == "ledger" || k.name == "full" {
					guardedByLedgerOrFull = true
				}
			}
		}
		if ledgerOther(form, rooted) && !guardedByLedgerOrFull {
			kinds["full"] = true
		}
	}
	kind := ""
	for _, k := range kindOrder {
		if kinds[k] {
			kind = k
			break
		}
	}
	return withLedger(kind, root, hasRoot, rels)
}

func withLedger(kind, root string, hasRoot bool, rels []string) (string, error) {
	listed, ok, err := ledgerTests(root, hasRoot)
	if err != nil {
		return "", err
	}
	if !ok {
		switch kind {
		case "ledger", "test", "cfg", "tla":
			return "unreadable", nil
		}
		return kind, nil
	}
	if kind == "" && hasRoot {
		for _, rel := range rels {
			if listed[rel] {
				if strings.HasSuffix(rel, ".cfg") {
					return "cfg", nil
				}
				return "test", nil
			}
		}
	}
	return kind, nil
}

//declscope:core

package ledger

import (
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const (
	findingsDir  = "tools/findings-ledger"
	kindsFile    = findingsDir + "/kinds.json"
	checksFile   = findingsDir + "/checks.json"
	entriesDir   = findingsDir + "/entries"
	severityHigh = "高"
	bodyLabel    = "直した指摘（台帳の id）"
)

var (
	entryFields = []string{"id", "kind", "severity", "origin", "location", "summary", "guards", "revert"}
	kindFields  = []string{"id", "name", "definition"}
	checkForms  = []string{"lint", "invariant"}
	scopes      = []string{"site", "kind"}
	entryID     = regexp.MustCompile(`^F(-[A-Z0-9]+)+$`)
	kindID      = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
	placeLine   = regexp.MustCompile(`:\d+(?:-\d+)?$`)
	gateNames   = []string{"findings_ledger.py", "property_mutants.py", "property_ledger.py"}
)

type Ledger struct {
	kinds, checks         map[string]Record
	kindOrder, checkOrder []string
	entries               []Record
	problems              []string
	present               bool
}

func pyRepr(v any) string {
	if s, ok := str(v); ok {
		return "'" + s + "'"
	}
	return pyText(v)
}

func parseFindings(files map[string]string) Ledger {
	l := Ledger{kinds: map[string]Record{}, checks: map[string]Record{}}
	_, l.present = files[kindsFile]
	rels := make([]string, 0, len(files))
	for rel := range files {
		rels = append(rels, rel)
	}
	sort.Strings(rels)
	for _, rel := range rels {
		v, err := decodeJSON(files[rel])
		if err != nil {
			l.problems = append(l.problems, fmt.Sprintf("%s: %s", rel, err))
			continue
		}
		key := map[string]string{kindsFile: "kinds", checksFile: "checks"}[rel]
		if key == "" {
			key = "findings"
		}
		obj, _ := v.(Record)
		items, ok := list(obj[key])
		recs := make([]Record, 0, len(items))
		for _, it := range items {
			r, isRec := it.(Record)
			ok = ok && isRec
			recs = append(recs, r)
		}
		if !ok {
			l.problems = append(l.problems, fmt.Sprintf("%s: 最上位は {\"%s\": [記載, ...]} の形にする", rel, key))
			continue
		}
		switch key {
		case "kinds":
			l.kindOrder = l.collect(l.kinds, l.kindOrder, recs, rel)
		case "checks":
			l.checkOrder = l.collect(l.checks, l.checkOrder, recs, rel)
		default:
			l.entries = append(l.entries, recs...)
		}
	}
	return l
}

func (l *Ledger) collect(into map[string]Record, order []string, items []Record, rel string) []string {
	for _, it := range items {
		id, ok := str(it["id"])
		if _, dup := into[id]; !ok || dup {
			l.problems = append(l.problems, fmt.Sprintf("%s: id が文字列でないか重なっている（%s）", rel, pyRepr(it["id"])))
			continue
		}
		into[id] = it
		order = append(order, id)
	}
	return order
}

func plainBadRel(p any) bool {
	s, ok := p.(string)
	return !text(p) || !ok || filepath.IsAbs(s) || containsDotDot(s)
}

func originOK(o any) bool {
	r, ok := o.(Record)
	if !ok || len(r) != 1 {
		return false
	}
	if pr, has := r["pr"]; has {
		n, isInt := intOf(pr)
		return isInt && n >= 1
	}
	loop, ok := r["loop"].(Record)
	if !ok || !sameKeys(loop, []string{"round", "theme"}) {
		return false
	}
	n, isInt := intOf(loop["round"])
	return isInt && n >= 1 && text(loop["theme"])
}

func shapeProblems(l Ledger) []string {
	var problems []string
	for _, p := range l.problems {
		problems = append(problems, "FL1 "+p)
	}
	for _, id := range l.kindOrder {
		k := l.kinds[id]
		if !sameKeys(k, kindFields) || !kindID.MatchString(id) || !text(k["id"]) || !text(k["name"]) || !text(k["definition"]) {
			problems = append(problems, fmt.Sprintf("FL1 種類 %s: 欄は %s（空でない文）、id は英小文字とハイフン", id, strings.Join(kindFields, "・")))
		}
	}
	for _, id := range l.checkOrder {
		c := l.checks[id]
		form, _ := str(c["form"])
		argv, okArgv := strList(c["argv"])
		cwd, hasCwd := c["cwd"]
		if !hasCwd {
			cwd = "."
		}
		if !inList(checkForms, form) || !okArgv || len(argv) == 0 || plainBadRel(cwd) {
			problems = append(problems, fmt.Sprintf("FL1 守り %s: form は %s、argv は空でない文字列の並び、cwd は相対パス", id, strings.Join(checkForms, "・")))
		}
	}
	seen := map[string]bool{}
	for _, e := range l.entries {
		problems = append(problems, entryShape(e, l.kinds, seen)...)
	}
	return problems
}

func entryShape(e Record, kinds map[string]Record, seen map[string]bool) []string {
	label := "FL1 項目 " + pyText(e["id"])
	if !sameKeys(e, entryFields) {
		return []string{fmt.Sprintf("%s: 欄は %s だけにする", label, strings.Join(entryFields, "・"))}
	}
	var out []string
	id, _ := str(e["id"])
	switch {
	case !entryID.MatchString(id):
		out = append(out, label+": id は F-XXX-01 の形にする")
	case seen[id]:
		out = append(out, label+": id が重なっている")
	default:
		seen[id] = true
	}
	if kind, _ := str(e["kind"]); kinds[kind] == nil {
		out = append(out, fmt.Sprintf("%s: 種類 %s が kinds.json に無い（定義を足してから使う）", label, pyRepr(e["kind"])))
	}
	if e["severity"] != severityHigh {
		out = append(out, label+": 台帳に載せるのは深刻度が高の指摘だけ")
	}
	if !originOK(e["origin"]) {
		out = append(out, label+": origin は {\"pr\": 番号} か {\"loop\": {\"round\": 周, \"theme\": テーマ}}")
	}
	location, okLoc := strList(e["location"])
	if !okLoc || len(location) == 0 || !allText(location) {
		out = append(out, label+": location は場所（パス、パス:行）の空でない並び")
	}
	if !text(e["summary"]) {
		out = append(out, label+": summary は空でない文")
	}
	if !guardsOK(e["guards"]) {
		out = append(out, label+": guards は {\"id\": 守りの id, \"scope\": site か kind} の空でない並び")
	}
	return append(out, revertProblems(label, e, location, okLoc)...)
}

func allText(l []string) bool {
	for _, s := range l {
		if strings.TrimSpace(s) == "" {
			return false
		}
	}
	return true
}

func guardsOK(v any) bool {
	l, ok := list(v)
	for _, g := range l {
		r, isRec := g.(Record)
		scope, _ := str(r["scope"])
		ok = ok && isRec && sameKeys(r, []string{"id", "scope"}) && text(r["id"]) && inList(scopes, scope)
	}
	return ok && len(l) > 0
}

func revertOK(v any) ([]Record, bool) {
	l, ok := list(v)
	out := make([]Record, 0, len(l))
	for _, m := range l {
		r, isRec := m.(Record)
		_, replaceStr := str(r["replace"])
		ok = ok && isRec && sameKeys(r, []string{"file", "find", "replace"}) && !plainBadRel(r["file"]) && text(r["find"]) && replaceStr
		out = append(out, r)
	}
	return out, ok && len(l) > 0
}

func placePath(p string) string { return placeLine.ReplaceAllString(strings.TrimSpace(p), "") }

func testLike(path string) bool {
	parts := strings.Split(strings.ReplaceAll(path, "\\", "/"), "/")
	name := parts[len(parts)-1]
	gate := false
	for _, g := range gateNames {
		gate = gate || name == g
	}
	return inList(parts[:len(parts)-1], "tests") || strings.HasPrefix(name, "test_") || strings.HasSuffix(name, "_test.py") || strings.HasSuffix(name, "_test.go") ||
		strings.HasPrefix(path, findingsDir+"/") || strings.HasPrefix(path, ledgerDir+"/") || strings.HasPrefix(path, gateDir+"/") || gate
}

func revertProblems(label string, e Record, location []string, okLoc bool) []string {
	reverts, ok := revertOK(e["revert"])
	if !ok {
		return []string{label + ": revert は直しを戻す変異 {file・find・replace} の空でない並び（file はリポジトリの中の相対パス）"}
	}
	if !okLoc {
		return nil
	}
	places, hit := map[string]bool{}, map[string]bool{}
	for _, p := range location {
		places[placePath(p)] = true
	}
	var out []string
	for _, m := range reverts {
		f, _ := str(m["file"])
		hit[f] = true
		if !places[f] || testLike(f) {
			out = append(out, fmt.Sprintf("%s: revert の file %s は、location に挙げた直しの場所のファイルにする（守りのテスト・台帳・通過判定・変異の道具を変える変異は数えない）", label, f))
		}
	}
	var missing []string
	for p := range places {
		if !hit[p] {
			missing = append(missing, p)
		}
	}
	sort.Strings(missing)
	for _, p := range missing {
		out = append(out, fmt.Sprintf("%s: location の %s を戻す変異が revert に無い（location に挙げた直しの場所のファイルには、どれも直しを戻す変異を当てる）", label, p))
	}
	return out
}

func keptProblems(base, head Ledger) []string {
	var problems []string
	for _, id := range base.kindOrder {
		if !sameValue(head.kinds[id], base.kinds[id]) || head.kinds[id] == nil {
			problems = append(problems, fmt.Sprintf("FL2 種類 %s: base にある種類が消えたか、定義が変わった", id))
		}
	}
	now := map[string]Record{}
	for _, e := range head.entries {
		now[pyText(e["id"])] = e
	}
	for _, old := range base.entries {
		id := pyText(old["id"])
		cur, ok := now[id]
		if !ok {
			problems = append(problems, fmt.Sprintf("FL2 項目 %s: base にある項目が消えた", id))
			continue
		}
		var changed []string
		for _, k := range entryFields {
			if k != "revert" && !sameValue(cur[k], old[k]) {
				changed = append(changed, k)
			}
		}
		if len(changed) > 0 {
			problems = append(problems, fmt.Sprintf("FL2 項目 %s: base から %s が変わった（変えてよいのは revert だけ）", id, strings.Join(changed, "・")))
		}
	}
	return problems
}

func addedEntries(base, head Ledger) []Record {
	old := map[string]bool{}
	for _, e := range base.entries {
		old[pyText(e["id"])] = true
	}
	var out []Record
	for _, e := range head.entries {
		if !old[pyText(e["id"])] {
			out = append(out, e)
		}
	}
	return out
}

func claimProblems(claimed []string, check bool, added []Record) []string {
	if !check {
		return nil
	}
	said, made := map[string]bool{}, map[string]bool{}
	for _, c := range claimed {
		said[c] = true
	}
	for _, e := range added {
		made[pyText(e["id"])] = true
	}
	var problems []string
	for _, id := range sortedSet(said, made) {
		problems = append(problems, fmt.Sprintf("FL3 %s: 本文の「%s」にあるのに、この差分で台帳に足していない", id, bodyLabel))
	}
	for _, id := range sortedSet(made, said) {
		problems = append(problems, fmt.Sprintf("FL3 %s: 台帳に足したのに、本文の「%s」に無い", id, bodyLabel))
	}
	return problems
}

func sortedSet(a, b map[string]bool) []string {
	var out []string
	for k := range a {
		if !b[k] {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

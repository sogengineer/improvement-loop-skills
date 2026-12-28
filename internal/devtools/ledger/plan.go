//declscope:core

// WHY: 選び方の写しを持つと本体の変更に追いつかないので、checkplan.Selected をそのまま使う
package ledger

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/devtools/checkplan"
)

const (
	planPath   = "tools/check-plan.json"
	selfPath   = "tools/property_ledger.py"
	mutantsPy  = "tools/property_mutants.py"
	goSelfPath = "internal/devtools/ledger/main.go"
	m1         = "M1"
)

var (
	requiredChecks = []string{"U1", "U2", "M1"}
	mutantGroups   = []string{"CORE", "SKL", "TLA", "P", "UNMATCHED", "PRP"}
	blockedFlags   = []string{"pr_only", "only_by_trigger", "covered_by"}
	scriptMarks    = map[string][]string{
		"U1": {"tests/run_parallel.py", "go test"}, "U2": {selfPath, "dev ledger"}, "M1": {mutantsPy, "dev ledger"},
	}
)

type planDoc struct {
	top   Record
	order []string
	raw   string
}

func loadPlan(data string) *planDoc {
	v, err := decodeJSON(data)
	top, ok := v.(Record)
	if err != nil || !ok {
		return nil
	}
	return &planDoc{top: top, order: tableOrder(data), raw: data}
}

func tableOrder(data string) []string {
	var parts map[string]json.RawMessage
	if json.Unmarshal([]byte(data), &parts) != nil {
		return nil
	}
	dec := json.NewDecoder(strings.NewReader(string(parts["table"])))
	var keys []string
	depth, expectKey := 0, true
	for {
		tok, err := dec.Token()
		if err != nil {
			return keys
		}
		switch t := tok.(type) {
		case json.Delim:
			if t == '{' || t == '[' {
				depth++
				continue
			}
			if depth--; depth == 1 {
				expectKey = true
			}
		case string:
			if depth == 1 && expectKey {
				keys = append(keys, t)
				expectKey = false
				continue
			}
			expectKey = expectKey || depth == 1
		default:
			expectKey = expectKey || depth == 1
		}
	}
}

func (p *planDoc) checks() []Record {
	l, _ := list(p.top["checks"])
	var out []Record
	for _, c := range l {
		if r, ok := c.(Record); ok {
			out = append(out, r)
		}
	}
	return out
}

func (p *planDoc) table() Record {
	t, _ := p.top["table"].(Record)
	return t
}

func entryCheck(e any) string {
	if s, ok := str(e); ok {
		return s
	}
	if r, ok := e.(Record); ok {
		s, _ := str(r["check"])
		return s
	}
	return ""
}

func requiredPart(p *planDoc) (checks Record, groups Record) {
	checks, groups = Record{}, Record{}
	if p == nil {
		return
	}
	for _, c := range p.checks() {
		id := pyText(c["id"])
		if inList(requiredChecks, id) {
			rest := Record{}
			for k, v := range c {
				if k != "label" {
					rest[k] = v
				}
			}
			checks[id] = rest
		}
	}
	for g, entries := range p.table() {
		switch e := entries.(type) {
		case string:
			groups[g] = e
		case []any:
			kept := []any{}
			for _, x := range e {
				if inList(requiredChecks, entryCheck(x)) {
					kept = append(kept, x)
				}
			}
			groups[g] = kept
		}
	}
	return
}

func g5SameAsBase(p, base *planDoc) []string {
	oc, og := requiredPart(base)
	nc, ng := requiredPart(p)
	var problems []string
	for _, c := range base.checks() {
		if id := pyText(c["id"]); oc[id] != nil && !sameValue(oc[id], nc[id]) {
			problems = append(problems, fmt.Sprintf("G5 %s: 検査 %s が base と違う（必須の検査は人だけが変える）", planPath, id))
		}
	}
	for _, g := range base.order {
		if old, ok := og[g]; ok && !sameValue(old, ng[g]) {
			problems = append(problems, fmt.Sprintf("G5 %s: 組 %s の必須の検査の項目が base と違う（人だけが変える）", planPath, g))
		}
	}
	return problems
}

func truthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case string:
		return x != ""
	case json.Number:
		f, _ := x.Float64() // WHY: 数でない値は 0 とみなし、偽として扱う
		return f != 0
	case []any:
		return len(x) > 0
	case Record:
		return len(x) > 0
	}
	return true
}

func argvWords(check Record) [][]string {
	var out [][]string
	cmds, _ := list(check["commands"])
	for _, c := range cmds {
		if r, ok := c.(Record); ok {
			if argv, ok := strList(r["argv"]); ok {
				out = append(out, argv)
			}
		}
	}
	return out
}

func planCheckProblems(checks map[string]Record) []string {
	var problems []string
	for _, id := range requiredChecks {
		check, found := checks[id]
		if !found {
			problems = append(problems, fmt.Sprintf("G5 %s: 検査 %s が無い", planPath, id))
			continue
		}
		if !mentions(check, scriptMarks[id]) {
			problems = append(problems, fmt.Sprintf("G5 %s: %s のコマンドに %s が無い", planPath, id, scriptMarks[id][0]))
		}
		if id == m1 {
			if check["pr_only"] != true {
				problems = append(problems, fmt.Sprintf("G5 %s: M1 が pr_only になっていない", planPath))
			}
			continue
		}
		for _, flag := range blockedFlags {
			if truthy(check[flag]) {
				problems = append(problems, fmt.Sprintf("G5 %s: %s に %s がある（どの群でも回さなくなる）", planPath, id, flag))
			}
		}
	}
	if u2, ok := checks["U2"]; ok {
		has := false
		for _, argv := range argvWords(u2) {
			has = has || (inList(argv, "verify") && inList(argv, "{base}"))
		}
		if !has {
			problems = append(problems, fmt.Sprintf("G5 %s: U2 に verify --base {base} のコマンドが無い", planPath))
		}
	}
	return problems
}

func mentions(check Record, marks []string) bool {
	for _, argv := range argvWords(check) {
		for _, m := range marks {
			if strings.Contains(strings.Join(argv, " "), m) {
				return true
			}
		}
	}
	return false
}

func g5Plan(p *planDoc) []string {
	if p == nil {
		return []string{fmt.Sprintf("G5 %s: 表の形が読めない", planPath)}
	}
	_, okChecks := list(p.top["checks"])
	if table := p.table(); !okChecks || table == nil {
		return []string{fmt.Sprintf("G5 %s: 表の形が読めない", planPath)}
	}
	byID := map[string]Record{}
	for _, c := range p.checks() {
		byID[pyText(c["id"])] = c
	}
	problems := planCheckProblems(byID)
	for _, group := range p.order {
		entries := p.table()[group]
		if entries == "all" {
			continue
		}
		names := map[string]bool{}
		l, _ := list(entries)
		for _, e := range l {
			if s, ok := str(e); ok {
				names[s] = true
			}
		}
		for _, need := range []string{"U1", "U2"} {
			if !names[need] {
				problems = append(problems, fmt.Sprintf("G5 %s: 組 %s が %s を必ず回す形になっていない", planPath, group, need))
			}
		}
		if inList(mutantGroups, group) && !names[m1] {
			problems = append(problems, fmt.Sprintf("G5 %s: 組 %s が M1（変異）を回す形になっていない", planPath, group))
		}
	}
	ids := map[string]bool{}
	gl, _ := list(p.top["groups"])
	for _, g := range gl {
		if r, ok := g.(Record); ok {
			ids[pyText(r["id"])] = true
		}
	}
	for _, g := range mutantGroups {
		if g != "UNMATCHED" && !ids[g] {
			problems = append(problems, fmt.Sprintf("G5 %s: 組 %s が表に無い", planPath, g))
		}
	}
	return problems
}

func m1Files(rows []row, root string) []string {
	files := map[string]bool{selfPath: true, mutantsPy: true}
	for _, folder := range []string{ledgerDir, mutantDir} {
		entries, _ := os.ReadDir(filepath.Join(root, folder)) // WHY: 読めない・無いフォルダは中身が無いものとして扱い、足りないことは別の検査（形・実在）が出す
		for _, e := range entries {
			if strings.HasSuffix(e.Name(), ".json") {
				files[folder+"/"+e.Name()] = true
			}
		}
	}
	if isFile(filepath.Join(root, goSelfPath)) {
		files[goSelfPath] = true
	}
	for _, r := range rows {
		test, ok := str(r.rec["test"])
		if kind, _ := str(r.rec["kind"]); ok && (kind == "core" || kind == "root") {
			files[strings.Split(test, "::")[0]] = true
			guards, _ := strList(r.rec["guards"])
			for _, g := range guards {
				files[g] = true
			}
		}
	}
	for _, m := range mutantRecords(root) {
		if f, ok := str(m["file"]); ok {
			files[f] = true
		}
	}
	out := make([]string, 0, len(files))
	for f := range files {
		out = append(out, f)
	}
	sort.Strings(out)
	return out
}

func g5Selection(p *planDoc, rows []row, root string) []string {
	var problems []string
	for _, path := range m1Files(rows, root) {
		chosen, err := checkplan.Selected([]byte(p.raw), []string{path})
		if err != nil {
			return []string{fmt.Sprintf("G5 %s: 選択を計算できない（%s）", planPath, err)}
		}
		if !slices.Contains(chosen, m1) {
			problems = append(problems, fmt.Sprintf("G5 %s: %s が変わっても M1 が選ばれない（組の globs が守るファイルを M1 を回す組から外している）", planPath, path))
		}
	}
	return problems
}

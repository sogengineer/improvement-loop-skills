//declscope:core

package ledger

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var (
	fields    = []string{"id", "claim", "kind", "test", "min_cases", "guards", "origin"}
	kinds     = []string{"core", "root", "tla"}
	fixed     = []string{"claim", "test", "kind", "guards"}
	pIDForm   = regexp.MustCompile(`^P(-[A-Z0-9]+)+$`)
	tIDForm   = regexp.MustCompile(`^T(-[A-Z0-9]+)+$`)
	anyIDForm = regexp.MustCompile(`^[A-Z]+(-[A-Z0-9]+)+$`)
	reviewTag = regexp.MustCompile(`-RV\d+`)
	guardFile = regexp.MustCompile(`^test_[a-z0-9_]*(propert|replay)[a-z0-9_]*\.py$`)
	goGuard   = regexp.MustCompile(`^[a-z0-9_]*(propert|replay)[a-z0-9_]*_test\.go$`)
)

type row struct {
	file string
	rec  Record
}

func parseLedger(names []string, files map[string]string) (rows []row, retired []Record, problems []string) {
	for _, name := range names {
		data, err := decodeJSON(files[name])
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s: %s", name, err))
			continue
		}
		key := "properties"
		if name == retiredRel {
			key = "retired"
		}
		obj, _ := data.(Record)
		items, ok := obj[key].([]any)
		recs := make([]Record, 0, len(items))
		for _, it := range items {
			r, isRec := it.(Record)
			ok = ok && isRec
			recs = append(recs, r)
		}
		if !ok {
			problems = append(problems, fmt.Sprintf("%s: 最上位は {\"%s\": [記載, ...]} の形にする", name, key))
			continue
		}
		if name == retiredRel {
			retired = append(retired, recs...)
			continue
		}
		for _, r := range recs {
			rows = append(rows, row{name, r})
		}
	}
	return rows, retired, problems
}

func headFiles(root string) ([]string, map[string]string) {
	entries, err := os.ReadDir(filepath.Join(root, ledgerDir))
	files := map[string]string{}
	var names []string
	if err != nil {
		return nil, files
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".json") && e.Type().IsRegular() {
			names = append(names, e.Name())
			files[e.Name()], _ = readText(root, ledgerDir+"/"+e.Name())
		}
	}
	sort.Strings(names)
	return names, files
}

func baseFiles(g Git, mb string) ([]string, map[string]string, []string) {
	code, out := g.Run("ls-tree", "-z", "--name-only", mb, "--", ledgerDir+"/")
	if code != 0 {
		return nil, nil, []string{"G2 base の台帳の一覧を取れない（git ls-tree が失敗）"}
	}
	files := map[string]string{}
	var names, problems []string
	for _, line := range strings.Split(out, "\x00") {
		name := strings.TrimPrefix(line, ledgerDir+"/")
		if line == "" || !strings.HasSuffix(name, ".json") || strings.Contains(name, "/") {
			continue
		}
		if c, body := g.Run("show", mb+":"+line); c == 0 {
			names = append(names, name)
			files[name] = body
		} else {
			problems = append(problems, fmt.Sprintf("G2 base の %s を取り出せない（git show が失敗）", line))
		}
	}
	return names, files, problems
}

func g1Shape(rows []row, retired []Record, root string) []string {
	var problems []string
	seen := map[string]string{}
	retiredIDs := map[string]bool{}
	for _, it := range retired {
		id, okID := str(it["id"])
		if !okID || !text(it["reason"]) {
			problems = append(problems, fmt.Sprintf("G1 %s: 引退の記載は id と reason（空でない文）を持つ: %s", retiredRel, pyText(it)))
		} else {
			retiredIDs[id] = true
		}
	}
	for _, r := range rows {
		label := r.file + ":" + pyText(r.rec["id"])
		if !sameKeys(r.rec, fields) {
			problems = append(problems, fmt.Sprintf("G1 %s: 欄は %s だけにする", label, strings.Join(fields, ", ")))
			continue
		}
		id, okID := str(r.rec["id"])
		form := map[string]*regexp.Regexp{"core": pIDForm, "root": pIDForm, "tla": tIDForm}[pyText(r.rec["kind"])]
		if !okID || (form != nil && !form.MatchString(id)) || !anyIDForm.MatchString(id) {
			problems = append(problems, fmt.Sprintf("G1 %s: id は テストの性質なら P-XXX-01、仕様の性質なら T-XXX-01 の形にする", label))
			continue
		}
		if prev, dup := seen[id]; dup {
			problems = append(problems, fmt.Sprintf("G1 %s: 記号が重複している（%s にもある）", label, prev))
		}
		seen[id] = r.file
		if retiredIDs[id] {
			problems = append(problems, fmt.Sprintf("G1 %s: 引退した記号を台帳に置いている", label))
		}
		problems = append(problems, fieldProblems(label, r.rec, root)...)
	}
	return problems
}

func inList(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func fieldProblems(label string, r Record, root string) []string {
	var out []string
	for _, key := range []string{"claim", "origin", "test"} {
		if !text(r[key]) {
			out = append(out, fmt.Sprintf("G1 %s: %s は空でない文にする", label, key))
		}
	}
	kind, _ := str(r["kind"])
	if !inList(kinds, kind) {
		out = append(out, fmt.Sprintf("G1 %s: kind は %s のどれか", label, strings.Join(kinds, "・")))
	}
	if !isCount(r["min_cases"]) {
		out = append(out, fmt.Sprintf("G1 %s: min_cases は1以上の整数", label))
	}
	guards, ok := strList(r["guards"])
	if !ok || len(guards) == 0 {
		out = append(out, fmt.Sprintf("G1 %s: guards は直したファイルの一覧（空にしない）", label))
	}
	for _, g := range guards {
		if bad := badRel(root, g); bad != "" {
			out = append(out, fmt.Sprintf("G1 %s: guards の%s", label, bad))
		} else if !isFile(filepath.Join(root, g)) {
			out = append(out, fmt.Sprintf("G1 %s: guards のファイルが無い（%s）", label, g))
		}
	}
	for _, key := range []string{"claim", "origin"} {
		if s, isStr := str(r[key]); isStr && reviewTag.MatchString(s) {
			out = append(out, fmt.Sprintf("G1 %s: %s にレビューの記号を書かない（バグの形を言葉で書く）", label, key))
		}
	}
	if test, isStr := str(r["test"]); isStr && inList(kinds, kind) {
		out = append(out, testPlaceProblems(label, test, kind, root)...)
	}
	return out
}

func testPlaceProblems(label, test, kind, root string) []string {
	parts := strings.Split(test, "::")
	switch {
	case kind == "tla":
		if len(parts) != 2 || !strings.HasSuffix(parts[0], ".cfg") || strings.TrimSpace(parts[1]) == "" {
			return []string{fmt.Sprintf("G1 %s: tla の test は <.cfg のパス>::<性質の名>", label)}
		}
	case strings.HasSuffix(parts[0], "_test.go"):
		if len(parts) != 2 || !strings.HasPrefix(parts[1], "Test") {
			return []string{fmt.Sprintf("G1 %s: Go の test は <パス>_test.go::<TestXxx の名>", label)}
		}
	case len(parts) != 3 || !strings.HasSuffix(parts[0], ".py") || parts[1] == "" || parts[2] == "":
		return []string{fmt.Sprintf("G1 %s: test は <パス>::<クラス>::<関数>", label)}
	case kind == "core" && !strings.HasPrefix(parts[0], engineTestDir):
		return []string{fmt.Sprintf("G1 %s: core の test は %s の下に置く", label, engineTestDir)}
	case kind == "root" && (!strings.HasPrefix(parts[0], "tests/") || strings.Count(parts[0], "/") != 1):
		return []string{fmt.Sprintf("G1 %s: root の test はリポジトリ直下の tests/ に置く", label)}
	}
	if bad := badRel(root, parts[0]); bad != "" {
		return []string{fmt.Sprintf("G1 %s: test の%s", label, bad)}
	}
	if !isFile(filepath.Join(root, parts[0])) {
		return []string{fmt.Sprintf("G1 %s: test のファイルが無い（%s）", label, parts[0])}
	}
	return nil
}

func g2Kept(base, head []row, retiredIDs map[string]bool) []string {
	now := map[string]Record{}
	for _, r := range head {
		now[pyText(r.rec["id"])] = r.rec
	}
	var problems []string
	for _, old := range base {
		id := pyText(old.rec["id"])
		if retiredIDs[id] {
			continue
		}
		cur, found := now[id]
		if !found {
			problems = append(problems, fmt.Sprintf("G2 %s: base にある記載が消えた（外すなら retired.json に理由を書く。人だけが書く）", id))
			continue
		}
		for _, key := range fixed {
			if !sameValue(cur[key], old.rec[key]) {
				problems = append(problems, fmt.Sprintf("G2 %s: %s が base と違う", id, key))
			}
		}
		before, after := old.rec["min_cases"], cur["min_cases"]
		if isCount(before) {
			b, _ := intOf(before)
			if a, ok := intOf(after); !isCount(after) || !ok || a < b {
				problems = append(problems, fmt.Sprintf("G2 %s: min_cases が減った（%s から %s）", id, pyText(before), pyText(after)))
			}
		}
	}
	return problems
}

func g4Names(rows []row) []string {
	var problems []string
	for _, r := range rows {
		test, ok := str(r.rec["test"])
		kind, _ := str(r.rec["kind"])
		if !ok || (kind != "core" && kind != "root") {
			continue
		}
		first := strings.Split(test, "::")[0]
		base := first[strings.LastIndex(first, "/")+1:]
		if !guardFile.MatchString(base) && !goGuard.MatchString(base) {
			problems = append(problems, fmt.Sprintf("G4 %s: %s が守りの型 test_*propert*.py・test_*replay*.py に合わない", pyText(r.rec["id"]), base))
		}
	}
	return problems
}

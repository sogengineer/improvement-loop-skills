//declscope:core

// WHY: 起動を持たない守りを黙って通すと、守りを回さないまま指摘が合格になる
package ledger

import (
	"fmt"
	"path/filepath"
	"strings"
)

type repoRunner struct {
	root   string
	checks map[string]Record
	run    Exec
}

func (r repoRunner) Resolve(id string) (*guard, string) {
	if strings.Contains(id, "::") {
		return r.example(id)
	}
	if _, ok := r.checks[id]; ok {
		return nil, "checks.json の lint・不変条件の守りは回せない（使う台帳が無いので起動を持たない。性質のテストか例のテストを守りにする）"
	}
	names, files := headFiles(r.root)
	rows, _, problems := parseLedger(names, files)
	for _, row := range rows {
		if pyText(row.rec["id"]) != id {
			continue
		}
		if kind, _ := str(row.rec["kind"]); kind != "core" && kind != "root" {
			return nil, fmt.Sprintf("性質の台帳の %s の性質は、変異の写しで回せない（Docker の検査が要る）。性質のテスト・lint・checks.json の不変条件を守りにする", kind)
		}
		test, _ := str(row.rec["test"])
		return &guard{id: id, form: "property", test: test, kind: pyText(row.rec["kind"])}, ""
	}
	why := "性質の台帳・checks.json・テストの名（パス::クラス::関数）のどれにも無い"
	if len(problems) > 0 {
		why += "（" + problems[0] + "）"
	}
	return nil, why
}

func (r repoRunner) example(test string) (*guard, string) {
	ref := parseRef(test)
	if rn := runnerFor(ref.path); rn == nil || badRel(r.root, ref.path) != "" || ref.name == "" || (ref.class == "" && !strings.HasSuffix(ref.path, ".go")) {
		return nil, "テストの名は <パス>::<クラス>::<関数>（Go は <パス>_test.go::<TestXxx>）"
	}
	if !isFile(filepath.Join(r.root, ref.path)) {
		return nil, fmt.Sprintf("テストのファイルが無い（%s）", ref.path)
	}
	kind := "root"
	if strings.HasPrefix(ref.path, engineDir+"/") {
		kind = "core"
	}
	return &guard{id: test, form: "example", test: test, kind: kind}, ""
}

func (r repoRunner) Unloadable(path string) string {
	rel := strings.Trim(strings.ReplaceAll(path, "\\", "/"), "/")
	var dirs []string
	for _, rn := range runners() {
		for _, d := range rn.copied("root") {
			dirs = append(dirs, d)
			if rel == d || strings.HasPrefix(rel, d+"/") {
				return ""
			}
		}
	}
	return fmt.Sprintf("変異の写しは %s だけを写し、ここは写しに入らない", strings.Join(dirs, "・"))
}

func (r repoRunner) row(g *guard, m Record) Record {
	row := Record{"id": g.id, "kind": g.kind, "test": g.test, "guards": []any{}}
	if m != nil {
		row["guards"] = []any{m["file"]}
	}
	return row
}

func (r repoRunner) extra(g *guard, m Record) []string {
	var out []string
	if g.test != "" {
		out = append(out, strings.Split(g.test, "::")[0])
	}
	if m != nil {
		out = append(out, pyText(m["file"]))
	}
	return out
}

func (r repoRunner) Baseline(g *guard) string {
	return baselineProblem(r.run, r.row(g, nil), r.root, r.extra(g, nil))
}

func (r repoRunner) Kills(g *guard, m Record) string {
	row := r.row(g, m)
	withID := Record{"id": g.id}
	for k, v := range m {
		withID[k] = v
	}
	if found := mutantProblems(row, withID, r.root); len(found) > 0 {
		return strings.Join(found, "；")
	}
	return runMutant(r.run, row, m, r.root, r.extra(g, m))
}

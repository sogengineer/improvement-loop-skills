//declscope:core

package ledger

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// WHY: 変異を流すのは PR の前だけなので、当て先の外れはここで見ないと直しの往復が増える
func mutantTargetProblems(root string) []string {
	rows, problems := loadDir(root, ledgerDir, "properties", retiredRel)
	mutants, more := loadDir(root, mutantDir, "mutants")
	problems = append(problems, more...)
	known := map[string]bool{}
	for _, r := range rows {
		id := pyText(r["id"])
		known[id] = true
		if kind, _ := str(r["kind"]); kind != "core" && kind != "root" {
			continue
		}
		n := 0
		for _, m := range mutants {
			if pyText(m["id"]) != id {
				continue
			}
			n++
			for _, p := range mutantProblems(r, m, root) {
				problems = append(problems, fmt.Sprintf("変異%d %s", n, p))
			}
		}
		if n == 0 {
			problems = append(problems, id+": 変異が無い")
		}
	}
	for _, m := range mutants {
		if !known[pyText(m["id"])] {
			problems = append(problems, pyText(m["id"])+": 台帳に無い記号の変異")
		}
	}
	if len(rows) == 0 {
		problems = append(problems, ledgerDir+": 性質が1つも読めない")
	}
	return problems
}

func TestEveryMutantTargetIsFoundExactlyOnce(t *testing.T) {
	// WHY: まとめて1つで出すと2行目以降にファイル名と行が付かず、検査の抜粋から変異の名が落ちる
	for _, p := range mutantTargetProblems(filepath.Join("..", "..", "..")) {
		t.Errorf("性質の変異の当て先が外れている: %s", p)
	}
}

func TestMutantTargetsFoundNowhereOrTwiceAreReportedWithNameAndFile(t *testing.T) {
	// WHY: newRepo は git を起こすので使わず、ファイルだけを置いて外のコマンドなしで確かめる
	root := t.TempDir()
	for rel, body := range map[string]string{
		"demo/demo.go": "n / 2\nm + 1\nm + 1\n",
		"tools/property-ledger/demo.json": `{"properties":[
			{"id":"P-DEMO-01","kind":"core","guards":["demo/demo.go"]},
			{"id":"P-DEMO-02","kind":"root","guards":["demo/demo.go"]}]}`,
		"tools/property-ledger/mutants/m.json": `{"mutants":[
			{"id":"P-DEMO-01","file":"demo/demo.go","find":"n / 2","replace":"n"},
			{"id":"P-DEMO-01","file":"demo/demo.go","find":"n * 9","replace":"n"},
			{"id":"P-DEMO-01","file":"demo/demo.go","find":"m + 1","replace":"m"},
			{"id":"P-GONE-01","file":"demo/demo.go","find":"n / 2","replace":"n"}]}`,
	} {
		full := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want := []string{
		"変異2 P-DEMO-01: find が demo/demo.go に 0 回当たる",
		"変異3 P-DEMO-01: find が demo/demo.go に 2 回当たる",
		"P-DEMO-02: 変異が無い",
		"P-GONE-01: 台帳に無い記号の変異",
	}
	got := mutantTargetProblems(root)
	if len(got) != len(want) {
		t.Fatalf("不合格の数が違う: %q", got)
	}
	for i := range want {
		if !strings.HasPrefix(got[i], want[i]) {
			t.Errorf("%d 件目が %q で始まらない: %q", i+1, want[i], got[i])
		}
	}
}

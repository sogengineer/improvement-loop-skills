//declscope:core

package ledger

import (
	"fmt"
	"strings"
)

func Verify(root, base string, baseRun bool, run Exec) []string {
	g := Git{Root: root}
	mb, ok := g.mergeBase(base)
	if !ok {
		return []string{fmt.Sprintf("base を取れない（git merge-base HEAD %s）", base)}
	}
	names, files := headFiles(root)
	rows, retired, problems := parseLedger(names, files)
	baseNames, baseFileText, fetch := baseFiles(g, mb)
	baseRows, baseRetired, baseProblems := parseLedger(baseNames, baseFileText)
	problems = append(problems, fetch...)
	for _, p := range baseProblems {
		problems = append(problems, "G2 base の台帳が読めない: "+p)
	}
	retiredIDs := map[string]bool{}
	for _, r := range retired {
		retiredIDs[pyText(r["id"])] = true
	}
	problems = append(problems, g1Shape(rows, retired, root)...)
	problems = append(problems, g2Kept(baseRows, rows, retiredIDs)...)
	for _, r := range baseRetired {
		if id := pyText(r["id"]); !retiredIDs[id] {
			problems = append(problems, fmt.Sprintf("G2 %s: base の引退の記載が消えた", id))
		}
	}
	problems = append(problems, g3Tests(rows, root, g, mb)...)
	problems = append(problems, g4Names(rows)...)
	problems = append(problems, g6TLA(rows, root, g, mb)...)
	plan, basePlan, planFetch := loadPlans(root, g, mb)
	shape := g5Plan(plan)
	problems = append(problems, planFetch...)
	problems = append(problems, shape...)
	if len(shape) == 0 {
		problems = append(problems, g5Selection(plan, rows, root)...)
	}
	if basePlan != nil {
		problems = append(problems, g5SameAsBase(plan, basePlan)...)
	}
	if baseRun {
		problems = append(problems, baseVersion(root, g, mb, "G7 base の版の通過判定が落ちた（この PR の版だけが弱い可能性）:\n%s", []string{"property", "verify", "--base", base}, run)...)
	}
	return problems
}

func loadPlans(root string, g Git, mb string) (plan, basePlan *planDoc, problems []string) {
	if body, ok := readText(root, planPath); ok {
		plan = loadPlan(body)
	}
	judged := false
	for _, self := range []string{selfPath, goSelfPath} {
		present, ok := g.existsIn(mb, self)
		if !ok {
			return plan, nil, []string{fmt.Sprintf("G5 base の %s の有無を取れない（git ls-tree が失敗）", self)}
		}
		judged = judged || present
	}
	if !judged {
		return plan, nil, nil
	}
	body, present, found := g.showBase(mb, planPath)
	for _, p := range found {
		problems = append(problems, strings.Replace(p, "G2", "G5", 1))
	}
	if !present {
		return plan, nil, problems
	}
	if basePlan = loadPlan(body); basePlan == nil {
		return plan, nil, []string{fmt.Sprintf("G5 base の %s が json として読めない", planPath)}
	}
	return plan, basePlan, nil
}

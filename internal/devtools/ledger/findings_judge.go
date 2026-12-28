//declscope:core

package ledger

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

var kindForms = []string{"property", "lint", "invariant"}

type guard struct {
	id, form, test, kind string
}

type Runner interface {
	Resolve(id string) (*guard, string)
	Baseline(g *guard) string
	Kills(g *guard, mutant Record) string
	Unloadable(path string) string
}

type memo struct {
	r        Runner
	resolved map[string]*resolved
	base     map[string]string
	killed   map[string]string
}

type resolved struct {
	g   *guard
	why string
}

func newMemo(r Runner) *memo {
	return &memo{r: r, resolved: map[string]*resolved{}, base: map[string]string{}, killed: map[string]string{}}
}

func (m *memo) resolve(id string) (*guard, string) {
	if _, ok := m.resolved[id]; !ok {
		g, why := m.r.Resolve(id)
		m.resolved[id] = &resolved{g, why}
	}
	return m.resolved[id].g, m.resolved[id].why
}

func (m *memo) baseline(g *guard) string {
	if _, ok := m.base[g.id]; !ok {
		m.base[g.id] = m.r.Baseline(g)
	}
	return m.base[g.id]
}

func (m *memo) kills(g *guard, mutant Record) string {
	data, _ := json.Marshal(mutant) // WHY: 組の見分けに使うだけで、変異は読み込みの時点で JSON として読めた値
	key := g.id + "\x00" + string(data)
	if _, ok := m.killed[key]; !ok {
		m.killed[key] = m.r.Kills(g, mutant)
	}
	return m.killed[key]
}

func peersOf(head Ledger, e Record) []Record {
	var out []Record
	for _, p := range head.entries {
		if p["kind"] == e["kind"] && p["id"] != e["id"] {
			out = append(out, p)
		}
	}
	return out
}

func peerIDs(peers []Record) string {
	ids := make([]string, 0, len(peers))
	for _, p := range peers {
		ids = append(ids, pyText(p["id"]))
	}
	return strings.Join(ids, "・")
}

func guardProblems(e Record, peers []Record, m *memo) []string {
	label := "項目 " + pyText(e["id"])
	problems, kindGuards := ownGuardProblems(e, m, label)
	for _, g := range kindGuards {
		for _, p := range kindGuardProblems(g, peers, m) {
			problems = append(problems, fmt.Sprintf("FL5 %s: %s", label, p))
		}
	}
	if len(peers) > 0 && len(kindGuards) == 0 {
		problems = append(problems, fmt.Sprintf("FL5 %s: 種類 %s は台帳に %d 件目なので、守りの1つを種類ごと（scope kind）にする（同じ種類の %s の変異もすべて落とす、性質・lint・不変条件の守り）",
			label, pyText(e["kind"]), len(peers)+1, peerIDs(peers)))
	}
	return problems
}

func ownGuardProblems(e Record, m *memo, label string) ([]string, []*guard) {
	var problems []string
	var kindGuards []*guard
	refs, _ := list(e["guards"])
	reverts, _ := list(e["revert"])
	for _, ref := range refs {
		r, _ := ref.(Record)
		g, why := m.resolve(pyText(r["id"]))
		if g == nil {
			problems = append(problems, fmt.Sprintf("FL4 %s: 守り %s を引けない（%s）", label, pyText(r["id"]), why))
			continue
		}
		if broken := m.baseline(g); broken != "" {
			problems = append(problems, fmt.Sprintf("FL4 %s: 守り %s が変異の前に通らない（%s）", label, g.id, broken))
			continue
		}
		for i, mut := range reverts {
			if reason := m.kills(g, asRecord(mut)); reason != "" {
				problems = append(problems, fmt.Sprintf("FL4 %s: 守り %s が直しを戻した変異%dで落ちない（%s）", label, g.id, i+1, reason))
			}
		}
		if r["scope"] == "kind" {
			kindGuards = append(kindGuards, g)
		}
	}
	return problems, kindGuards
}

func asRecord(v any) Record {
	r, _ := v.(Record)
	return r
}

func kindGuardProblems(g *guard, peers []Record, m *memo) []string {
	var problems []string
	if !inList(kindForms, g.form) {
		problems = append(problems, fmt.Sprintf("守り %s の形は %s。種類ごとの守りは %s のどれか（箇所ごとの例のテストは数えない）", g.id, g.form, strings.Join(kindForms, "・")))
	}
	anyRevert := false
	for _, p := range peers {
		reverts, _ := list(p["revert"])
		anyRevert = anyRevert || len(reverts) > 0
		for i, mut := range reverts {
			reason := "変異の形が読めない"
			if r, ok := mut.(Record); ok {
				reason = m.kills(g, r)
			}
			if reason != "" {
				problems = append(problems, fmt.Sprintf("種類ごとの守り %s が、同じ種類の %s の直しを戻した変異%dで落ちない（%s）", g.id, pyText(p["id"]), i+1, reason))
			}
		}
	}
	if !anyRevert && len(peers) > 0 {
		problems = append(problems, fmt.Sprintf("同じ種類の %s に直しを戻す変異が無く、種類ごとかを確かめられない", peerIDs(peers)))
	}
	return problems
}

func placeProblems(e Record, r Runner) []string {
	var out []string
	locs, _ := strList(e["location"])
	seen := map[string]bool{}
	var paths []string
	for _, p := range locs {
		if pp := placePath(p); !seen[pp] {
			seen[pp] = true
			paths = append(paths, pp)
		}
	}
	sort.Strings(paths)
	for _, p := range paths {
		if why := r.Unloadable(p); why != "" {
			out = append(out, fmt.Sprintf("FL7 項目 %s: location の %s は守りを載せられない場所（%s）。台帳に載せず、PR の本文の「%s」に `%s` を書く", pyText(e["id"]), p, why, unloadableLabel, p))
		}
	}
	return out
}

const unloadableLabel = "守りを載せられない場所の高の指摘"

func copiedRevertProblems(e Record, peers []Record, label string) []string {
	var out []string
	reverts, _ := list(e["revert"])
	for i, mut := range reverts {
		var same []string
		for _, p := range peers {
			if pr, ok := list(p["revert"]); ok {
				for _, other := range pr {
					if sameValue(other, mut) {
						same = append(same, pyText(p["id"]))
						break
					}
				}
			}
		}
		if len(same) > 0 {
			out = append(out, fmt.Sprintf("FL5 %s: revert の変異%dが、同じ種類の %s の変異と同じ（この項目の直しを戻す変異にする）", label, i+1, strings.Join(same, "・")))
		}
	}
	return out
}

func judge(base, head Ledger, claimed []string, checkClaim bool, r Runner, only map[string]bool) []string {
	var problems []string
	for _, p := range base.problems {
		problems = append(problems, "FL0 base の台帳: "+p)
	}
	shape := shapeProblems(head)
	problems = append(problems, shape...)
	problems = append(problems, keptProblems(base, head)...)
	if len(head.entries) > 0 && !head.present {
		problems = append(problems, "FL1 "+kindsFile+" が無いのに項目がある")
	}
	added := addedEntries(base, head)
	problems = append(problems, claimProblems(claimed, checkClaim, added)...)
	if len(shape) > 0 || len(problems) > 0 {
		return problems
	}
	m := newMemo(r)
	for _, e := range added {
		if only != nil && !only[pyText(e["id"])] {
			continue
		}
		if stuck := placeProblems(e, r); len(stuck) > 0 {
			problems = append(problems, stuck...)
			continue
		}
		peers := peersOf(head, e)
		problems = append(problems, copiedRevertProblems(e, peers, "項目 "+pyText(e["id"]))...)
		problems = append(problems, guardProblems(e, peers, m)...)
	}
	old := map[string]any{}
	for _, e := range base.entries {
		old[pyText(e["id"])] = e["revert"]
	}
	for _, e := range head.entries {
		if prev, ok := old[pyText(e["id"])]; ok && !sameValue(e["revert"], prev) {
			label := fmt.Sprintf("項目 %s（base から動かした revert）", pyText(e["id"]))
			problems = append(problems, copiedRevertProblems(e, peersOf(head, e), label)...)
			own, _ := ownGuardProblems(e, m, label)
			problems = append(problems, own...)
		}
	}
	return problems
}

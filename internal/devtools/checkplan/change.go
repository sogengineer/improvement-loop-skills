//declscope:core

// WHY: 表が読めないのに差分だけで選ぶと回すべき検査が抜けうるので、すべて回す理由にする
package checkplan

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

const (
	baseReadable = iota
	baseUnreadable
	baseMalformed
)

func baseTable(wt worktree, rev string) (table, int) {
	data, ok := wt.readAt(rev, tableRel)
	trimmed := strings.TrimSpace(string(data))
	if !ok || !json.Valid([]byte(trimmed)) || !strings.HasPrefix(trimmed, "{") {
		return table{}, baseUnreadable
	}
	t, err := decodeTable([]byte(trimmed))
	if err != nil {
		return table{}, baseMalformed
	}
	return t, baseReadable
}

func changedGroups(old, now table) []string {
	names := map[string]bool{}
	canons := func(t table) map[string]string {
		out := map[string]string{}
		for _, g := range t.groups {
			if _, seen := out["g"+g.ID]; !seen {
				out["g"+g.ID], names[g.ID] = g.canon, true
			}
		}
		for _, r := range t.rows {
			if _, seen := out["r"+r.group]; !seen {
				out["r"+r.group], names[r.group] = r.canon, true
			}
		}
		return out
	}
	before, after := canons(old), canons(now)
	var changed []string
	for _, name := range sortedKeys(names) {
		if before["g"+name] != after["g"+name] || before["r"+name] != after["r"+name] {
			changed = append(changed, name)
		}
	}
	return changed
}

func rowIsAll(t table, id string) bool {
	r, ok := find(t.rows, id)
	return ok && r.all
}

func tableChanges(old table, state int, now table, files, diff []string) tableChange {
	switch state {
	case baseUnreadable:
		return tableChange{forcedAll: "base の検査の表を読めない"}
	case baseMalformed:
		return tableChange{forcedAll: "base の検査の表の形が違う"}
	}
	keys := map[string]bool{}
	for k := range old.others {
		keys[k] = true
	}
	for k := range now.others {
		keys[k] = true
	}
	for _, k := range sortedKeys(keys) {
		ov, ook := old.others[k]
		nv, nok := now.others[k]
		if ook != nok || ov != nv {
			return tableChange{forcedAll: fmt.Sprintf("検査の表の %s が変わった", k)}
		}
	}
	var before *plan
	if len(diff) > 0 {
		p, err := selectPlan(old, selectInput{files: diff, occasion: occasionPR})
		if err != nil {
			return tableChange{forcedAll: "base の検査の表の形が違う"}
		}
		before = &p
	}
	changed := changedGroups(old, now)
	var all []string
	for _, g := range changed {
		if rowIsAll(old, g) || rowIsAll(now, g) {
			all = append(all, g)
		}
	}
	if len(all) > 0 {
		return tableChange{forcedAll: fmt.Sprintf("すべて回す組（%s）の定義が変わった", strings.Join(all, "・"))}
	}
	paths := map[string]bool{}
	for _, p := range append(append([]string(nil), files...), diff...) {
		paths[p] = true
	}
	var moved [][3]string
	for _, p := range sortedKeys(paths) {
		if a, b := old.groupOf(p, nil), now.groupOf(p, nil); a != b {
			if rowIsAll(old, a) || rowIsAll(now, b) {
				return tableChange{forcedAll: fmt.Sprintf("すべて回す組へのファイルの当たり方が変わった（%s: %s から %s）", p, a, b)}
			}
			moved = append(moved, [3]string{p, a, b})
		}
	}
	return perCheckChanges(old, now, changed, moved, before)
}

func perCheckChanges(old, now table, changed []string, moved [][3]string, before *plan) tableChange {
	var keys []string
	texts := map[string]string{}
	for _, g := range changed {
		keys = append(keys, g)
		texts[g] = fmt.Sprintf("検査の表の組 %s が変わった", g)
	}
	fixed := len(keys)
	for i := len(moved) - 1; i >= 0; i-- {
		m := moved[i]
		if slices.Contains(keys[:fixed], m[2]) {
			continue
		}
		if _, seen := texts[m[2]]; !seen {
			keys = append(keys, m[2])
		}
		texts[m[2]] = fmt.Sprintf("検査の表で %s の組が変わった（%s から %s）", m[0], m[1], m[2])
	}
	found := map[string][]string{}
	for _, id := range keys {
		r, _ := find(now.rows, id)
		for _, e := range r.entries {
			found[e.Check] = append(found[e.Check], texts[id])
		}
	}
	for _, c := range now.checks {
		oc, ok := find(old.checks, c.ID)
		ot, otOK := find(old.triggers, c.ID)
		nt, ntOK := find(now.triggers, c.ID)
		if !ok || oc.canon != c.canon || otOK != ntOK || (ntOK && ot.canon != nt.canon) {
			found[c.ID] = append(found[c.ID], fmt.Sprintf("検査の表の %s の定義が変わった", c.ID))
		}
	}
	if before != nil && before.forcedAll == "" {
		for _, id := range before.order {
			if _, ok := find(now.checks, id); ok {
				found[id] = append(found[id], "変える前の検査の表でもこの差分で選ばれていた")
			}
		}
	}
	return tableChange{reasons: found}
}

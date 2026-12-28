//declscope:core

package checkplan

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
)

const (
	occasionPR    = "pr"
	occasionCheck = "check"
	reasonRunAll  = "すべて回す（上の判定）"
)

type groupFiles struct {
	group string
	files []string
}

type tableChange struct {
	forcedAll string
	reasons   map[string][]string
}

type selectInput struct {
	files                                []string
	versionOnly                          map[string]bool
	forcedAll, base, mergeBase, occasion string
	chrome                               string
	change                               tableChange
}

type plan struct {
	base, mergeBase, forcedAll, occasion string
	files, order, deferred               []string
	groups                               []groupFiles
	reasons                              map[string][]string
	coversAll                            bool
}

func selectPlan(t table, in selectInput) (plan, error) {
	p := plan{base: in.base, mergeBase: in.mergeBase, files: append([]string(nil), in.files...), occasion: in.occasion, coversAll: true}
	index := map[string]int{}
	for _, path := range in.files {
		id := t.groupOf(path, in.versionOnly)
		if _, ok := index[id]; !ok {
			index[id] = len(p.groups)
			p.groups = append(p.groups, groupFiles{group: id})
		}
		p.groups[index[id]].files = append(p.groups[index[id]].files, path)
	}
	var err error
	if p.forcedAll, err = forcedReason(t, in, p.groups); err != nil {
		return plan{}, err
	}
	p.reasons = baseReasons(t, in, p.groups, p.forcedAll != "")
	for _, tr := range t.triggers {
		if hit, ok := tr.globs.first(in.files); ok {
			label := ""
			if c, found := find(t.checks, tr.check); found {
				label = c.triggerLabel()
			}
			p.reasons[tr.check] = append(p.reasons[tr.check], fmt.Sprintf("%sが差分にある（%s）", label, hit))
		}
	}
	for id, texts := range in.change.reasons {
		p.reasons[id] = append(p.reasons[id], texts...)
	}
	for _, c := range t.checks {
		if in.chrome != "" && c.UsesChrome {
			p.reasons[c.ID] = append(p.reasons[c.ID], in.chrome)
		}
	}
	addNeeds(t.checks, p.reasons)
	for _, c := range t.checks {
		if _, ok := p.reasons[c.CoveredBy]; c.CoveredBy != "" && ok {
			delete(p.reasons, c.ID)
		}
	}
	finishPlan(t, &p)
	return p, nil
}

func Selected(tableData []byte, files []string) ([]string, error) {
	t, err := decodeTable(tableData)
	if err != nil {
		return nil, err
	}
	p, err := selectPlan(t, selectInput{files: files, occasion: occasionPR})
	if err != nil {
		return nil, err
	}
	return p.order, nil
}

func finishPlan(t table, p *plan) {
	atCheck := p.occasion == occasionCheck
	for _, c := range t.checks {
		if _, ok := p.reasons[c.ID]; ok && atCheck && c.BeforePR {
			p.deferred = append(p.deferred, c.ID)
		}
	}
	for _, id := range p.deferred {
		delete(p.reasons, id)
	}
	for _, c := range t.checks {
		_, chosen := p.reasons[c.ID]
		if chosen {
			p.order = append(p.order, c.ID)
		}
		if !chosen && !c.OnlyByTrigger && c.CoveredBy == "" && (!atCheck || !c.BeforePR) {
			p.coversAll = false
		}
	}
}

func forcedReason(t table, in selectInput, groups []groupFiles) (string, error) {
	if len(in.files) == 0 && in.forcedAll == "" {
		in.forcedAll = "差分が0件で判定できない"
	}
	var why []string
	for _, w := range []string{in.forcedAll, in.change.forcedAll} {
		if w != "" {
			why = append(why, w)
		}
	}
	labels := t.groupLabels()
	labels[unmatched] = "どの組にも当たらないファイル"
	for _, g := range groups {
		r, ok := find(t.rows, g.group)
		if !ok {
			return "", fmt.Errorf("検査の表の table に組 %s の行が無い", g.group)
		}
		if r.all {
			why = append(why, fmt.Sprintf("%sが差分にある（%s）", labels[g.group], g.files[0]))
		}
	}
	return strings.Join(why, "。"), nil
}

func baseReasons(t table, in selectInput, groups []groupFiles, all bool) map[string][]string {
	reasons := map[string][]string{}
	if all {
		for _, c := range t.checks {
			if !c.OnlyByTrigger {
				reasons[c.ID] = []string{reasonRunAll}
			}
		}
		return reasons
	}
	for _, g := range groups {
		r, _ := find(t.rows, g.group)
		for _, e := range r.entries {
			if !e.gated {
				if !slices.Contains(reasons[e.Check], g.group) {
					reasons[e.Check] = append(reasons[e.Check], g.group)
				}
			} else if hit, ok := e.globs.first(in.files); ok {
				reasons[e.Check] = append(reasons[e.Check], fmt.Sprintf("%s（%s）", g.group, hit))
			}
		}
	}
	return reasons
}

func addNeeds(checks []check, reasons map[string][]string) {
	var installers []string
	byID := map[string]check{}
	var todo []check
	for _, c := range checks {
		byID[c.ID] = c
		if c.InstallsDeps {
			installers = append(installers, c.ID)
		}
		if _, ok := reasons[c.ID]; ok {
			todo = append(todo, c)
		}
	}
	for len(todo) > 0 {
		c := todo[0]
		todo = todo[1:]
		needs := [][2]string{{c.Requires, c.ID + " の前提"}}
		for _, i := range installers {
			if c.UsesDeps {
				needs = append(needs, [2]string{i, c.ID + " が使う依存を入れ直す"})
			}
		}
		for _, n := range needs {
			target, known := byID[n[0]]
			if _, has := reasons[n[0]]; known && !has {
				reasons[n[0]] = []string{n[1]}
				todo = append(todo, target)
			}
		}
	}
}

func withoutVersionKey(value any) any {
	switch v := value.(type) {
	case map[string]any:
		out := make(map[string]any, len(v))
		for k, child := range v {
			if k != "core_version" {
				out[k] = withoutVersionKey(child)
			}
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, child := range v {
			out[i] = withoutVersionKey(child)
		}
		return out
	}
	return value
}

func versionOnlyFiles(wt worktree, mergeBase string, t table, files []string) map[string]bool {
	var patterns []string
	for _, g := range t.groups {
		if g.versionOnly {
			patterns = append(patterns, g.Patterns...)
		}
	}
	matcher := newGlobs(patterns)
	found := map[string]bool{}
	for _, path := range files {
		if !matcher.match(path) {
			continue
		}
		before, ok := wt.readAt(mergeBase, path)
		after, present := wt.ReadWorking(path)
		var oldValue, newValue any
		if !ok || !present || json.Unmarshal(before, &oldValue) != nil || json.Unmarshal(after, &newValue) != nil {
			continue
		}
		if reflect.DeepEqual(withoutVersionKey(oldValue), withoutVersionKey(newValue)) {
			found[path] = true
		}
	}
	return found
}

func buildPlan(wt worktree, t table, base string, all bool, chrome, occasion string) (plan, error) {
	in := selectInput{base: base, occasion: occasion, chrome: chrome}
	if all {
		in.forcedAll = "--all が指定された"
	}
	mb, ok := wt.mergeBase(base)
	if !ok {
		if in.forcedAll == "" {
			in.forcedAll = fmt.Sprintf("merge-base を取れない（base=%s）", base)
		}
		return selectPlan(t, in)
	}
	files, err := wt.changedFiles(mb)
	if err != nil {
		return plan{}, err
	}
	in.files, in.mergeBase, in.versionOnly = files, mb, versionOnlyFiles(wt, mb, t, files)
	if slices.Contains(files, tableRel) {
		listed, err := wt.tracked()
		if err != nil {
			in.change = tableChange{forcedAll: "リポジトリのファイルの一覧を取れない"}
		} else {
			old, state := baseTable(wt, mb)
			in.change = tableChanges(old, state, t, listed, files)
		}
	}
	return selectPlan(t, in)
}

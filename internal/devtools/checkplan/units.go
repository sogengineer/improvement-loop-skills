//declscope:core

// WHY: 検査の間に入力が変わっても控えると、検査していない中身が次から省かれる
package checkplan

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"sort"
	"strings"
)

const (
	specCheckPackage = "./internal/devtools/tlacheck/..."
	ledgerDir        = "tools/property-ledger/"
	mutantDir        = "tools/property-ledger/mutants/"
)

var (
	reuseEnv = regexp.MustCompile(`^(?:PATH|PYTHONPATH|PYTHONHASHSEED|CI|CHROME_BIN|TZ|LANG|LC_ALL|NODE_OPTIONS|NODE_ENV)$` +
		`|^(?:PROPERTY_|FIX_PROPERTY_|STOP_TABLE_|MUTATION_|LOOP_|VITEST)|^(?:GO[A-Z0-9]*|CGO_[A-Z0-9_]+)$`)
	unitFlag        = map[string]string{"T1": "--spec", "M1": "--ledger"}
	extendsPattern  = regexp.MustCompile(`\bEXTENDS\b\s*([A-Za-z_]\w*(?:\s*,\s*[A-Za-z_]\w*)*)`)
	instancePattern = regexp.MustCompile(`\bINSTANCE\s+([A-Za-z_]\w*)`)
	modulePattern   = regexp.MustCompile(`\bMODULE\s+([A-Za-z_]\w*)`)
	cfgPattern      = regexp.MustCompile(`\[\s*([A-Za-z_]\w*)\s*\]`)
	standardModules = map[string]bool{
		"Naturals": true, "Integers": true, "Reals": true, "Sequences": true, "FiniteSets": true, "Bags": true, "TLC": true,
		"TLCExt": true, "RealTime": true, "Randomization": true, "Json": true, "IOUtils": true, "CSV": true, "Toolbox": true,
		"TLAPS": true, "_TLCTrace": true,
	}
)

func (t *tool) treeUnit(c check, tr trees, problem, mergeBase, chrome string) unit {
	in := newInputs()
	if tr == (trees{}) {
		if problem == "" {
			problem = "木のハッシュを取れない"
		}
		in.unknown = append(in.unknown, problem)
	}
	if mergeBase == "" {
		in.unknown = append(in.unknown, "merge-base が無い")
	}
	if c.BuildsImage {
		in.unknown = append(in.unknown, "Docker で組む検査は外の物（土台の像）に依るので使い回さない")
	}
	var chromeValue any
	if c.UsesChrome {
		chromeValue = chrome
		if chrome == "" {
			in.unknown = append(in.unknown, "Chrome の版を読めない")
		}
	}
	env := map[string]any{}
	for _, kv := range os.Environ() {
		if k, v, ok := strings.Cut(kv, "="); ok && reuseEnv.MatchString(k) {
			env[k] = v
		}
	}
	extra := map[string]any{"trees": treesValue(tr), "merge_base": mergeBase, "toolchain": t.toolchain(), "env": hashOf(canonicalJSON(env)), "chrome": chromeValue}
	return unit{check: c.ID, name: treeUnitName, label: c.ID, in: in, extra: extra}
}

func treesValue(tr trees) any {
	if tr == (trees{}) {
		return nil
	}
	return map[string]any{"work": tr.work, "index": tr.index, "head": tr.head}
}

func (t *tool) decideTrees(p plan, checks map[string]check, noSkip bool, chrome string, tr trees, problem string) map[string]decision {
	found := map[string]decision{}
	var installers, todo []string
	for _, id := range p.order {
		found[id] = t.decide(t.treeUnit(checks[id], tr, problem, p.mergeBase, chrome), noSkip, checks[id].Commands)
		if checks[id].InstallsDeps {
			installers = append(installers, id)
		}
		if !found[id].skip {
			todo = append(todo, id)
		}
	}
	for len(todo) > 0 {
		id := todo[0]
		todo = todo[1:]
		needs := [][2]string{{checks[id].Requires, "組み立てた物"}}
		for _, i := range installers {
			if checks[id].UsesDeps {
				needs = append(needs, [2]string{i, "入れ直した依存（node_modules）"})
			}
		}
		for _, n := range needs {
			if old, ok := found[n[0]]; ok && old.skip {
				old.skip, old.hit = false, nil
				old.reason = fmt.Sprintf("%s が%sを使うので、前の結果を使わずに流す", id, n[1])
				found[n[0]] = old
				todo = append(todo, n[0])
			}
		}
	}
	return found
}

func (t *tool) recordPassed(ran []decision, derive func() []unit, commands []command) []string {
	if t.dir == "" {
		return []string{keepNote + "ので控えない"}
	}
	after := map[string]unit{}
	for _, u := range derive() {
		after[u.name] = u
	}
	head, when := t.wt.headLabel(), t.now().Format("2006-01-02 15:04")
	var notes []string
	for _, d := range ran {
		u, ok := after[d.unit.name]
		if d.digest == "" || !ok || len(u.in.unknown) > 0 {
			notes = append(notes, d.unit.label+": 指紋を取れていないので控えない")
			continue
		}
		digest, manifest, _ := t.fingerprint(u, commands)
		if digest != d.digest {
			notes = append(notes, d.unit.label+": 検査の間に入力が変わったので控えない")
			continue
		}
		if err := t.record(decision{unit: u, digest: digest, manifest: manifest}, head, when); err != nil {
			notes = append(notes, fmt.Sprintf("%s: 控えを書けない（%s）", d.unit.label, err))
		}
	}
	for _, n := range notes {
		say(t.out, "控え: "+n)
	}
	return notes
}

func (t *tool) recordTree(c check, d decision, mergeBase, chrome string) []string {
	return t.recordPassed([]decision{d}, func() []unit {
		tr, problem := t.wt.trees()
		return []unit{t.treeUnit(c, tr, problem, mergeBase, chrome)}
	}, c.Commands)
}

func (t *tool) runTree(c check, d decision, run func() int, mergeBase, chrome string) (code int, note string) {
	if d.skip && d.hit != nil {
		return 0, fmt.Sprintf("前の結果を使った（%s・%s）", d.hit[1], d.hit[0])
	}
	say(t.out, c.ID+": "+d.reason)
	if code = run(); code != 0 {
		return code, "落ちた（控えない）"
	}
	if notes := t.recordTree(c, d, mergeBase, chrome); len(notes) > 0 {
		return 0, "流した（" + notes[0] + "）"
	}
	return 0, "流した"
}

func (t *tool) runUnits(c check, run func(extra []string) int, noSkip bool) (code int, note string, decisions []decision) {
	derive := func() ([]unit, []string) {
		listed, err := t.wt.Files()
		if err != nil {
			return nil, []string{"git でリポジトリのファイルの一覧を取れない"}
		}
		return t.units(c.ID, listed)
	}
	units, problems := derive()
	if len(problems) > 0 || len(units) == 0 {
		why := strings.Join(problems, "；")
		if why == "" {
			why = "単位が無い"
		}
		say(t.out, fmt.Sprintf("%s の単位を決められないので丸ごと流す（%s）。控えない", c.ID, why))
		if code = run(nil); code != 0 {
			return code, "落ちた", nil
		}
		return 0, "流した（単位を決められず、控えない）", nil
	}
	lines := []string{fmt.Sprintf("| %s の単位 | 判定 | 理由 |", c.ID), "|---|---|---|"}
	var todo []decision
	var args []string
	for _, u := range units {
		d := t.decide(u, noSkip, c.Commands)
		decisions = append(decisions, d)
		verdict := "省く"
		if !d.skip {
			verdict = "流す"
			todo = append(todo, d)
			args = append(args, unitFlag[c.ID], u.name)
		}
		lines = append(lines, fmt.Sprintf("| %s | %s | %s |", u.label, verdict, d.reason))
	}
	say(t.out, strings.Join(lines, "\n")+"\n")
	skipped := len(decisions) - len(todo)
	if len(todo) == 0 {
		return 0, fmt.Sprintf("省いた（%d 単位すべて、前に通った版と入力が同じ）", skipped), decisions
	}
	if skipped == 0 {
		args = nil
	}
	if code = run(args); code != 0 {
		return code, fmt.Sprintf("落ちた（流した %d・省いた %d。控えない）", len(todo), skipped), decisions
	}
	t.recordPassed(todo, func() []unit {
		after, _ := derive()
		return after
	}, c.Commands)
	if skipped > 0 {
		return 0, fmt.Sprintf("一部を省いた（流した %d・省いた %d）", len(todo), skipped), decisions
	}
	return 0, fmt.Sprintf("流した（%d 単位）", len(todo)), decisions
}

func stripSpecComments(text string) string {
	var out []byte
	depth := 0
	for i := 0; i < len(text); {
		switch {
		case strings.HasPrefix(text[i:], "(*"):
			depth++
			i += 2
		case depth > 0 && strings.HasPrefix(text[i:], "*)"):
			depth--
			i += 2
		case depth > 0:
			i++
		case strings.HasPrefix(text[i:], `\*`):
			if end := strings.Index(text[i:], "\n"); end >= 0 {
				i += end
			} else {
				i = len(text)
			}
		default:
			out = append(out, text[i])
			i++
		}
	}
	return string(out)
}

func specRefs(text string) []string {
	body := stripSpecComments(text)
	refs, inner := map[string]bool{}, map[string]bool{}
	for _, m := range extendsPattern.FindAllStringSubmatch(body, -1) {
		for _, name := range strings.Split(m[1], ",") {
			refs[strings.TrimSpace(name)] = true
		}
	}
	for _, m := range instancePattern.FindAllStringSubmatch(body, -1) {
		refs[m[1]] = true
	}
	for _, m := range modulePattern.FindAllStringSubmatch(body, -1) {
		inner[m[1]] = true
	}
	for name := range inner {
		delete(refs, name)
	}
	return sortedKeys(refs)
}

// WHY: 仕様の検査（tlacheck）が写すファイルを同じ導き方で決めるので、ここだけ公開にする
func SpecInputs(read func(string) ([]byte, bool), spec string, listed []string) (files, unknown []string) {
	in := specInputs(read, spec, listed)
	return sortedKeys(in.files), in.unknown
}

func specInputs(read func(string) ([]byte, bool), spec string, listed []string) inputs {
	folder := ""
	if i := strings.LastIndex(spec, "/"); i >= 0 {
		folder = spec[:i+1]
	}
	out := newInputs()
	var unknown, pending []string
	cfg := strings.TrimSuffix(spec, ".tla") + ".cfg"
	if slices.Contains(listed, cfg) {
		out.files[cfg] = true
		body, ok := read(cfg)
		seen := map[string]bool{}
		for _, m := range cfgPattern.FindAllStringSubmatch(stripSpecComments(string(body)), -1) {
			seen[m[1]] = true
		}
		pending = sortedKeys(seen)
		if !ok {
			unknown = append(unknown, cfg+" を読めない")
		}
	}
	for queue := []string{spec}; len(queue) > 0 || len(pending) > 0; {
		names := pending
		if len(queue) > 0 {
			rel := queue[0]
			queue, names = queue[1:], nil
			switch {
			case out.files[rel]:
			case !slices.Contains(listed, rel):
				unknown = append(unknown, rel+" が無い")
			default:
				out.files[rel] = true
				body, ok := read(rel)
				names = specRefs(string(body))
				if !ok {
					unknown = append(unknown, rel+" を読めない")
				}
			}
		} else {
			pending = nil
		}
		for _, name := range names {
			if target := folder + name + ".tla"; slices.Contains(listed, target) {
				queue = append(queue, target)
			} else if !standardModules[name] {
				unknown = append(unknown, fmt.Sprintf("%s: モジュール %s を見つけられない（仕様の横にも標準のモジュールにも無い）", spec, name))
			}
		}
	}
	sort.Strings(unknown)
	out.unknown = slices.Compact(unknown)
	return out
}

func (t *tool) units(check string, listed []string) (units []unit, problems []string) {
	if check != "T1" {
		for _, rel := range listed {
			name := strings.TrimPrefix(rel, ledgerDir)
			if !strings.HasPrefix(rel, ledgerDir) || strings.Contains(name, "/") || !strings.HasSuffix(name, ".json") || name == "retired.json" {
				continue
			}
			in := newInputs()
			in.files[rel] = true
			in.unknown = []string{"台帳の性質が指すテストの入力は、台帳を Go のテストの名前へ移すまで導けない"}
			units = append(units, unit{check: "M1", name: name, label: name, in: in})
		}
		return units, nil
	}
	specs, err := t.wt.SpecFiles()
	if err != nil || len(specs) == 0 {
		return nil, []string{"追跡している仕様が無いか、git で一覧を取れない"}
	}
	tool := newInputs()
	sources, err := t.sources(specCheckPackage)
	if err != nil {
		tool.unknown = append(tool.unknown, "仕様の検査の口の Go のファイルを導けない（"+err.Error()+"）")
	}
	for _, s := range sources {
		tool.files[s] = true
	}
	for _, spec := range specs {
		label := strings.TrimSuffix(spec[strings.LastIndex(spec, "/")+1:], ".tla")
		units = append(units, unit{check: "T1", name: spec, label: label, in: tool.merge(specInputs(t.wt.ReadWorking, spec, listed))})
	}
	return units, nil
}

func (t *tool) lintInputs(tb table, listed []string) []string {
	tools, err := t.sources(checkPlanPackage)
	var problems []string
	if err != nil {
		problems = append(problems, "検査の選び方の口の Go のファイルを導けない（"+err.Error()+"）")
	}
	for _, check := range []string{"T1", "M1"} {
		units, why := t.units(check, listed)
		for _, w := range why {
			problems = append(problems, fmt.Sprintf("%s: 単位を決められない（%s）", check, w))
		}
		files := map[string]bool{}
		for _, u := range units {
			for f := range u.in.files {
				files[f] = true
			}
		}
		for _, f := range tools {
			files[f] = true
		}
		for _, rel := range listed {
			if name := strings.TrimPrefix(rel, mutantDir); check == "M1" && strings.HasPrefix(rel, mutantDir) && strings.HasSuffix(rel, ".json") && !strings.Contains(name, "/") {
				files[rel] = true
			}
		}
		for _, f := range sortedKeys(files) {
			chosen, err := selectPlan(tb, selectInput{files: []string{f}, occasion: occasionPR})
			if err != nil || !slices.Contains(chosen.order, check) {
				problems = append(problems, fmt.Sprintf("%s: 入力 %s が変わっても %s が選ばれない（check-plan.json の引き金・組が取りこぼしている）", check, f, check))
			}
		}
	}
	return problems
}

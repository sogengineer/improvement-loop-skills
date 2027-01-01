//declscope:core

package checkplan

import (
	"fmt"
	"math"
	"os"
	"slices"
	"strings"
)

const (
	runsScheme  = 1
	tenth       = 10
	turnMarkKey = "LOOPCTL_CHECK_TURN"
	resultRan   = "ran"
	resultReuse = "reused"
	resultPart  = "partly"
	resultFail  = "failed"
	stampLayout = "2006-01-02T15:04:05-07:00"
)

type outcome struct {
	check, result string
	seconds       float64
	from          []string
}

func round1(value float64) float64 {
	return math.Round(value*tenth) / tenth
}

func (t *tool) runCommands(c check, base string, extra []string) int {
	first := 0
	for i, cmd := range c.Commands {
		argv := append([]string(nil), cmd.Argv...)
		if len(extra) > 0 && i == len(c.Commands)-1 {
			argv = append(argv, extra...)
		}
		for j := range argv {
			argv[j] = strings.ReplaceAll(argv[j], "{base}", base)
		}
		ran := command{Cwd: cmd.Cwd, Argv: argv}
		t.seen.reset()
		if code := t.runCommand(ran, c.BuildsImage); code != 0 {
			t.broke = append(t.broke, t.seen.excerpt(ran)...)
			if first == 0 {
				first = code
			}
		}
	}
	return first
}

func (t *tool) runOne(c check, d decision, p plan, base, chrome string, noSkip bool) (code int, note string, done outcome) {
	begin := t.mono()
	done = outcome{check: c.ID, result: resultRan}
	if _, ok := unitFlag[c.ID]; ok && !d.skip {
		var decisions []decision
		code, note, decisions = t.runUnits(c, func(extra []string) int { return t.runCommands(c, base, extra) }, noSkip)
		skipped := 0
		for _, u := range decisions {
			if u.skip {
				skipped++
			}
		}
		switch {
		case len(decisions) > 0 && skipped == len(decisions):
			done.result = resultReuse
		case skipped > 0:
			done.result = resultPart
		}
		if code == 0 && t.dir != "" {
			t.recordTree(c, d, p.mergeBase, chrome)
		}
	} else {
		code, note = t.runTree(c, d, func() int { return t.runCommands(c, base, nil) }, p.mergeBase, chrome)
		if d.skip {
			done.result, done.from = resultReuse, d.hit
		}
	}
	if code != 0 {
		done.result = resultFail
	}
	done.seconds = round1(t.mono() - begin)
	return code, note, done
}

func (t *tool) run(p plan, tb table, chrome string, noSkip bool) int {
	started, begin := t.now().Format(stampLayout), t.mono()
	checks := map[string]check{}
	var installers []string
	for _, c := range tb.checks {
		checks[c.ID] = c
		if c.InstallsDeps && slices.Contains(p.order, c.ID) {
			installers = append(installers, c.ID)
		}
	}
	base := p.base
	if base == "" {
		base = tb.baseDefault
	}
	tr, problem := t.wt.trees()
	decisions := t.decideTrees(p, checks, noSkip, chrome, tr, problem)
	var rows [][2]string
	var done []outcome
	code := 0
	var failed []failedCheck
	var held []heldCheck
	missing := map[string]bool{}
	reinstall := reinstallOnce(checks, func(c command) int { return t.runCommand(c, false) })
	for _, id := range p.order {
		say(t.out, fmt.Sprintf("\n=== %s %s ===", id, checks[id].Label))
		if why := heldBy(checks[id], decisions[id].skip, missing, installers, reinstall); why != "" {
			say(t.out, fmt.Sprintf("%s: 流していない（%s）", id, why))
			missing[id] = true
			held = append(held, heldCheck{check: id, why: why})
			rows = append(rows, [2]string{id, "流していない（" + why + "）"})
			continue
		}
		t.broke = nil
		exit, note, one := t.runOne(checks[id], decisions[id], p, base, chrome, noSkip)
		done = append(done, one)
		rows = append(rows, [2]string{id, note})
		if exit != 0 {
			missing[id] = true
			failed = append(failed, failedCheck{check: id, code: exit, lines: t.broke})
			if code == 0 {
				code = exit
			}
		}
	}
	t.recordChrome(tb, done, code, chrome)
	t.appendRunEntry(p, tr, started, begin, code, done)
	if code != 0 {
		say(t.out, "\n"+formatSummary(rows, tb)+"\n"+formatFailures(failed, held))
		return code
	}
	say(t.out, "\n"+formatSummary(rows, tb)+"\n選んだ検査はすべて通った（前の結果を使った検査は、前に通ったときと入力が同じもの）")
	return 0
}

func (t *tool) recordChrome(tb table, done []outcome, code int, current string) {
	passed := map[string]bool{}
	for _, d := range done {
		passed[d.check] = d.result != resultFail
	}
	chromeChecks := 0
	for _, c := range tb.checks {
		if c.UsesChrome {
			chromeChecks++
			if !passed[c.ID] {
				return
			}
		}
	}
	if code != 0 || current == "" || chromeChecks == 0 {
		return
	}
	if err := recordChrome(current); err != nil {
		say(t.out, fmt.Sprintf("Chrome の版の控えを書けなかった（次回も Chrome を使う検査を回す）: %s", err))
	}
}

func orNil(ok bool, value string) any {
	if !ok {
		return nil
	}
	return value
}

func (t *tool) appendRunEntry(p plan, tr trees, started string, begin float64, code int, done []outcome) {
	if t.dir == "" {
		return
	}
	ran, reused, checks, notReached, deferred := []any{}, []any{}, []any{}, []any{}, []any{}
	reached := map[string]bool{}
	for _, d := range done {
		reached[d.check] = true
		if d.result == resultReuse {
			reused = append(reused, d.check)
		} else {
			ran = append(ran, d.check)
		}
		var from any
		if d.from != nil {
			from = map[string]any{"head": d.from[0], "time": d.from[1]}
		}
		checks = append(checks, map[string]any{"check": d.check, "result": d.result, "seconds": d.seconds, "from": from})
	}
	for _, id := range p.order {
		if !reached[id] {
			notReached = append(notReached, id)
		}
	}
	for _, id := range p.deferred {
		deferred = append(deferred, id)
	}
	head, hasHead := t.wt.headID()
	entry := map[string]any{
		"scheme": runsScheme, "started": started, "finished": t.now().Format(stampLayout), "seconds": round1(t.mono() - begin),
		"root": t.root, "head": orNil(hasHead, head), "trees": treesValue(tr), "base": p.base, "merge_base": orNil(p.mergeBase != "", p.mergeBase),
		"stage": p.occasion, "files": len(p.files), "turn": os.Getenv(turnMarkKey) != "",
		"forced_all": orNil(p.forcedAll != "", p.forcedAll), "exit_code": code,
		"ran": ran, "reused": reused, "not_reached": notReached, "deferred": deferred, "checks": checks,
	}
	if err := t.appendRun(canonicalJSON(entry)); err != nil {
		say(t.out, "回した記録を書けなかった: "+err.Error())
	}
}

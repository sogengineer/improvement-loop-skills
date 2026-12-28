//declscope:core

// WHY: エンジンが「回す」の行と「判定: すべて回す」の字を読むので、変えると組と理由を取れない
package checkplan

import (
	"fmt"
	"io"
	"slices"
	"strings"
)

const shortRevision = 9

var heavyHead = []string{"## 重い検査と流す基準（tools/check-plan.json から導いた）", "", "| 重い検査 | 目標（分） | 選ぶ組 | 差分のファイルで絞る組 | 引き金 |", "|---|---|---|---|---|"}

var summaryHead = []string{"## 省いた検査と流した検査", "", "| 検査 | 結果 |", "|---|---|"}

func say(out io.Writer, text string) {
	_, _ = fmt.Fprintln(out, text) // WHY: 出力先に書けないときは知らせる先が無く、終了コードで伝える
}

func firstRunes(text string, n int) string {
	if runes := []rune(text); len(runes) > n {
		return string(runes[:n])
	}
	return text
}

func joinOr(items []string) string {
	if len(items) == 0 {
		return "-"
	}
	return strings.Join(items, "、")
}

func chromeReason(current string, hasCurrent bool, recorded string, hasRecorded bool) string {
	switch {
	case !hasCurrent:
		return "Chrome の版を読めない"
	case !hasRecorded:
		return fmt.Sprintf("前回 Chrome を使う検査を通したときの Chrome の版の控えが無い（今は %s）", current)
	case recorded != current:
		return fmt.Sprintf("Chrome の版が変わった（%s から %s）", recorded, current)
	}
	return ""
}

func formatPlan(p plan, t table) string {
	head, base := "なし", p.base
	if p.mergeBase != "" {
		head = firstRunes(p.mergeBase, shortRevision)
	}
	if base == "" {
		base = "-"
	}
	occasion := "段: " + p.occasion
	if p.occasion == occasionCheck {
		occasion += "（変異は PR の前の段で回す）"
	}
	verdict := "差分の組から選んだ"
	if p.forcedAll != "" {
		verdict = "すべて回す（" + p.forcedAll + "）"
	}
	lines := []string{"## 検査の選び方", "", fmt.Sprintf("- 差分: base=%s・merge-base=%s・%d ファイル", base, head, len(p.files)), "- " + occasion, "- 判定: " + verdict, ""}
	if len(p.groups) > 0 {
		lines = append(lines, "| 組 | ファイル数 | 例 |", "|---|---|---|")
		labels := t.groupLabels()
		for _, g := range p.groups {
			label, ok := labels[g.group]
			if !ok {
				label = "未分類"
			}
			lines = append(lines, fmt.Sprintf("| %s %s | %d | %s |", g.group, label, len(g.files), g.files[0]))
		}
		lines = append(lines, "")
	}
	lines = append(lines, "| 検査 | 判定 | 理由 |", "|---|---|---|")
	for _, c := range t.checks {
		name := c.ID + " " + c.Label
		_, parentChosen := p.reasons[c.CoveredBy]
		switch {
		case len(p.reasons[c.ID]) > 0:
			lines = append(lines, fmt.Sprintf("| %s | 回す | %s |", name, strings.Join(p.reasons[c.ID], "、")))
		case slices.Contains(p.deferred, c.ID):
			lines = append(lines, fmt.Sprintf("| %s | 回さない | check の段では外す（決定 B。PR の前の段で1回回す） |", name))
		case c.CoveredBy != "" && parentChosen:
			lines = append(lines, fmt.Sprintf("| %s | 回さない | %s に含まれる |", name, c.CoveredBy))
		default:
			lines = append(lines, fmt.Sprintf("| %s | 回さない | 引き金の組が差分に無い |", name))
		}
	}
	return strings.Join(lines, "\n") + "\n"
}

func formatSummary(rows [][2]string, t table) string {
	labels := t.checkLabels()
	lines := make([]string, 0, len(rows)+len(summaryHead))
	lines = append(lines, summaryHead...)
	for _, r := range rows {
		lines = append(lines, fmt.Sprintf("| %s %s | %s |", r[0], labels[r[0]], r[1]))
	}
	return strings.Join(lines, "\n") + "\n"
}

func missingRows(t table, files []string, versionOnly, deleted map[string]bool) [][2]string {
	var out [][2]string
	for _, path := range files {
		if deleted[path] {
			continue
		}
		if g := t.groupOf(path, versionOnly); g == unmatched || slices.Contains(t.noRows, g) {
			out = append(out, [2]string{path, g})
		}
	}
	return out
}

func verifyImpact(wt worktree, t table, base string, out io.Writer) int {
	mb, ok := wt.mergeBase(base)
	if !ok {
		say(out, fmt.Sprintf("merge-base を取れない（base=%s）", base))
		return 1
	}
	files, err := wt.changedFiles(mb)
	if err != nil {
		say(out, err.Error())
		return 1
	}
	gone, err := wt.deletedFiles(mb)
	if err != nil {
		say(out, err.Error())
		return 1
	}
	deleted := make(map[string]bool, len(gone))
	for _, path := range gone {
		deleted[path] = true
	}
	missing := missingRows(t, files, versionOnlyFiles(wt, mb, t, files), deleted)
	if len(missing) == 0 {
		say(out, fmt.Sprintf("差分の %d ファイルは、どれも表に行がある", len(files)))
		return 0
	}
	labels := t.groupLabels()
	labels[unmatched] = "どの組にも当たらない"
	lines := []string{fmt.Sprintf("表に行の無いファイルが差分に %d 件ある（選び漏れを作らないため落とす）:", len(missing))}
	for _, m := range missing {
		lines = append(lines, fmt.Sprintf("- %s（%s %s）", m[0], m[1], labels[m[1]]))
	}
	lines = append(lines, "直し方: tools/check-plan.json の groups に、このファイルの型と回す検査の行を足す（受け皿の組に入れない）")
	say(out, strings.Join(lines, "\n")+"\n")
	return 1
}

func formatHeavy(t table) string {
	labels := t.checkLabels()
	lines := make([]string, 0, len(t.timing.heavy)+len(heavyHead))
	lines = append(lines, heavyHead...)
	for _, target := range t.timing.heavy {
		var groups, narrowed, triggers []string
		for _, r := range t.rows {
			g, _ := find(t.groups, r.group)
			for _, e := range r.entries {
				switch {
				case r.all || e.Check != target.check:
				case e.gated:
					narrowed = append(narrowed, fmt.Sprintf("%s（%s）", r.group, strings.Join(e.IfAny, "・")))
				default:
					groups = append(groups, r.group+" "+g.Label)
				}
			}
		}
		if tr, ok := find(t.triggers, target.check); ok {
			triggers = tr.patterns
		}
		lines = append(lines, fmt.Sprintf("| %s %s | %s | %s | %s | %s |", target.check, labels[target.check], formatNumber(target.minutes),
			joinOr(groups), joinOr(narrowed), joinOr(triggers)))
	}
	return strings.Join(lines, "\n") + "\n"
}

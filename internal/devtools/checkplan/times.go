//declscope:core

package checkplan

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

const (
	startedWidth  = 16
	secondsInMin  = 60
	headOfMinutes = "| 検査 | 種類 | 流した回数 | 中央値（分） | 最大（分） | 目標（分） |"
)

type runRecord map[string]any

func parseRuns(lines []string) ([]runRecord, int) {
	var runs []runRecord
	broken := 0
	for _, line := range lines {
		dec := json.NewDecoder(bytes.NewReader([]byte(line)))
		dec.UseNumber()
		var r map[string]any
		if dec.Decode(&r) != nil {
			broken++
		} else if _, ok := r["checks"].([]any); !ok {
			broken++
		} else {
			runs = append(runs, r)
		}
	}
	return runs, broken
}

func textOf(value any, fallback string) string {
	switch v := value.(type) {
	case nil:
		return fallback
	case string:
		return v
	case json.Number:
		return v.String()
	case bool:
		return map[bool]string{true: "True", false: "False"}[v]
	}
	return fmt.Sprint(value)
}

type checkSeconds struct {
	check   string
	seconds float64
}

func ranChecks(r runRecord) []checkSeconds {
	var out []checkSeconds
	items, _ := r["checks"].([]any)
	for _, raw := range items {
		row, ok := raw.(map[string]any)
		if result := row["result"]; ok && (result == resultRan || result == resultFail || result == resultPart) {
			seconds, _ := row["seconds"].(json.Number)
			f, _ := seconds.Float64() // WHY: 時間は表示に使うだけなので、数でない秒は 0 にする
			out = append(out, checkSeconds{textOf(row["check"], "None"), f})
		}
	}
	return out
}

func splitSeconds(r runRecord, heavy map[string]bool) (fast, slow float64) {
	for _, c := range ranChecks(r) {
		if heavy[c.check] {
			slow += c.seconds
		} else {
			fast += c.seconds
		}
	}
	return fast, slow
}

func placeOf(r runRecord) string {
	root := strings.TrimRight(textOf(r["root"], ""), "/")
	if root = root[strings.LastIndex(root, "/")+1:]; root == "" {
		return "-"
	}
	return root
}

func median(values []float64) float64 {
	sorted := append([]float64(nil), values...)
	sort.Float64s(sorted)
	n := len(sorted)
	switch {
	case n == 0:
		return 0
	case n%2 == 1:
		return sorted[n/2]
	}
	return (sorted[n/2-1] + sorted[n/2]) / 2
}

func minutes(seconds float64) string {
	return strconv.FormatFloat(seconds/secondsInMin, 'f', 1, 64)
}

func formatNumber(value float64) string {
	return strconv.FormatFloat(value, 'g', -1, 64)
}

func formatTimes(runs []runRecord, t table, broken int) string {
	tm := t.timing
	heavy, goals := map[string]bool{}, map[string]float64{}
	for _, h := range tm.heavy {
		heavy[h.check], goals[h.check] = true, h.minutes
	}
	lines := []string{
		"## 検査の時間（runs.jsonl から。時間は落とす条件にしない）", "",
		fmt.Sprintf("- 記録 %d 回・読めない行 %d。目標: 速い検査の1回 %s分・重い検査に当たらないテーマ %s分・当たるテーマ %s分",
			len(runs), broken, formatNumber(tm.fast), formatNumber(tm.light), formatNumber(tm.heavyTheme)), "",
		headOfMinutes, "|---|---|---|---|---|---|",
	}
	var order []string
	seconds := map[string][]float64{}
	for _, r := range runs {
		for _, c := range ranChecks(r) {
			if _, ok := seconds[c.check]; !ok {
				order = append(order, c.check)
			}
			seconds[c.check] = append(seconds[c.check], c.seconds)
		}
	}
	sort.SliceStable(order, func(i, j int) bool { return median(seconds[order[i]]) > median(seconds[order[j]]) })
	var candidates []string
	for _, check := range order {
		mid, kind, goalText, top := median(seconds[check]), "速い", "-", seconds[check][0]
		if heavy[check] {
			kind = "重い"
		}
		for _, s := range seconds[check] {
			top = max(top, s)
		}
		if goal, ok := goals[check]; ok {
			goalText = formatNumber(goal)
			if mid > goal*secondsInMin {
				candidates = append(candidates, fmt.Sprintf("%s: 中央値 %s分が目標 %s分を超える", check, minutes(mid), goalText))
			}
		}
		lines = append(lines, fmt.Sprintf("| %s | %s | %d | %s | %s | %s |", check, kind, len(seconds[check]), minutes(mid), minutes(top), goalText))
	}
	var passed []float64
	for _, r := range runs {
		if fast, _ := splitSeconds(r, heavy); textOf(r["exit_code"], "") == "0" && fast > 0 {
			passed = append(passed, fast)
		}
	}
	if mid := median(passed); mid > tm.fast*secondsInMin {
		candidates = append(candidates, fmt.Sprintf("速い検査: 通った回の1回の中央値 %s分が目標 %s分を超える", minutes(mid), formatNumber(tm.fast)))
	}
	lines = append(lines, "", "| 始め | 作業の場所 | stage | 速い（分） | 重い（分） | 終了コード |", "|---|---|---|---|---|---|")
	for _, r := range runs {
		fast, slow := splitSeconds(r, heavy)
		lines = append(lines, fmt.Sprintf("| %s | %s | %s | %s | %s | %s |", firstRunes(textOf(r["started"], "-"), startedWidth), placeOf(r),
			textOf(r["stage"], "-"), minutes(fast), minutes(slow), textOf(r["exit_code"], "-")))
	}
	lines = append(lines, "", "| 作業の場所 | 回数 | 流した合計（分） | 重い検査 | 目標（分） | 超えたか |", "|---|---|---|---|---|---|")
	lines = append(lines, placeRows(runs, heavy, tm)...)
	lines = append(lines, "", "### 消す・まとめるの候補", "")
	if len(candidates) == 0 {
		lines = append(lines, "- 無し")
	}
	for _, c := range candidates {
		lines = append(lines, "- "+c)
	}
	return strings.Join(lines, "\n") + "\n"
}

func placeRows(runs []runRecord, heavy map[string]bool, tm timing) []string {
	type place struct {
		runs    int
		seconds float64
		heavy   bool
	}
	var order []string
	found := map[string]*place{}
	for _, r := range runs {
		name := placeOf(r)
		if found[name] == nil {
			found[name] = &place{}
			order = append(order, name)
		}
		found[name].runs++
		for _, c := range ranChecks(r) {
			found[name].seconds += c.seconds
			found[name].heavy = found[name].heavy || heavy[c.check]
		}
	}
	lines := make([]string, 0, len(order))
	for _, name := range order {
		p := found[name]
		goal, hit, over := tm.light, "当たらない", "内"
		if p.heavy {
			goal, hit = tm.heavyTheme, "当たる"
		}
		if p.seconds > goal*secondsInMin {
			over = "超えた"
		}
		lines = append(lines, fmt.Sprintf("| %s | %d | %s | %s | %s | %s |", name, p.runs, minutes(p.seconds), hit, formatNumber(goal), over))
	}
	return lines
}

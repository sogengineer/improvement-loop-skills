//declscope:core

package tlacheck

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var (
	statesPattern    = regexp.MustCompile(`(\d+) states generated, (\d+) distinct states found`)
	invariantPattern = regexp.MustCompile(`Invariant (\S+) is violated`)
	temporalPattern  = regexp.MustCompile(`Temporal properties were violated|Action property (\S+) is violated`)
	propertyPattern  = regexp.MustCompile(`(?m)^(?:INVARIANT|PROPERTY)\s+(\S+)`)
	headPattern      = regexp.MustCompile(`(?m)^State \d+: .*$`)
	actionPattern    = regexp.MustCompile(`(?m)^State \d+: <(.*?)(?: line \d+.*)?>\s*$`)
	blockEnd         = regexp.MustCompile(`\n(?:Error:|\d+ states generated|Finished)`)
	assignSplit      = regexp.MustCompile(`(?:^|\n)/\\ `)
	digestMismatch   = regexp.MustCompile(`(?i)digest mismatch`)
	baseMetadata     = regexp.MustCompile(`failed to resolve source metadata for (\S+)`)
)

type state struct {
	keys   []string
	values []value
}

type verdict struct {
	name       string
	passed     bool
	states     string
	properties []string
	note       string
	broken     string
	trace      []state
	actions    []string
}

func parseStates(text string) string {
	if found := statesPattern.FindStringSubmatch(text); found != nil {
		if n, err := strconv.Atoi(found[2]); err == nil {
			return strconv.Itoa(n)
		}
	}
	return ""
}

func brokenProperty(text string) string {
	if m := invariantPattern.FindStringSubmatch(text); m != nil {
		return m[1]
	}
	if m := temporalPattern.FindStringSubmatch(text); m != nil {
		if m[1] != "" {
			return m[1]
		}
		return "（時間の性質）"
	}
	if strings.Contains(text, "Deadlock reached") {
		return "行き止まり（次の状態が無い）"
	}
	return ""
}

func configProperties(cfg string) []string {
	matches := propertyPattern.FindAllStringSubmatch(cfg, -1)
	out := make([]string, 0, len(matches))
	for _, m := range matches {
		out = append(out, m[1])
	}
	return out
}

func fingerprintFailures(output string) []string {
	var found []string
	if digestMismatch.MatchString(output) {
		found = append(found, "検査器（tla2tools.jar）")
	}
	if m := baseMetadata.FindStringSubmatch(output); m != nil {
		found = append(found, fmt.Sprintf("土台のイメージ（%s）", strings.SplitN(m[1], "@", 2)[0]))
	}
	return found
}

func parseTrace(text string) ([]state, error) {
	var states []state
	for _, block := range headPattern.Split(text, -1)[1:] {
		if i := strings.Index(block, "\n\n"); i >= 0 {
			block = block[:i]
		}
		var s state
		for _, part := range assignSplit.Split(strings.TrimSpace(blockEnd.Split(block, 2)[0]), -1) {
			if strings.TrimSpace(part) == "" {
				continue
			}
			name, rest, _ := strings.Cut(part, " = ")
			v, err := (&reader{tokens: tokenPattern.FindAllString(rest, -1)}).read()
			if err != nil {
				return nil, err
			}
			s.keys, s.values = append(s.keys, strings.TrimSpace(name)), append(s.values, v)
		}
		states = append(states, s)
	}
	return states, nil
}

func parseActions(text string) []string {
	matches := actionPattern.FindAllStringSubmatch(text, -1)
	names := make([]string, 0, len(matches))
	for _, m := range matches {
		names = append(names, strings.TrimSpace(m[1]))
	}
	return names
}

func renderTrace(trace []state, actions []string) string {
	var names []string
	seen := map[string]bool{}
	for _, s := range trace {
		for _, k := range s.keys {
			if !seen[k] {
				seen[k] = true
				names = append(names, k)
			}
		}
	}
	lines := make([]string, 0, len(trace)+2)
	lines = append(lines, "| 番号 | 動作 | "+strings.Join(names, " | ")+" |", "|---|---|"+strings.Repeat("---|", len(names)))
	for i, s := range trace {
		action := "-"
		if i < len(actions) {
			action = actions[i]
		}
		cells := make([]string, len(names))
		for j, name := range names {
			cells[j] = `"-"`
			for at, k := range s.keys {
				if k == name {
					cells[j] = strings.ReplaceAll(s.values[at].dump(false), "|", `\|`)
					break
				}
			}
		}
		lines = append(lines, fmt.Sprintf("| %d | %s | %s |", i+1, action, strings.Join(cells, " | ")))
	}
	return strings.Join(lines, "\n")
}

func (v verdict) report() string {
	mark, states, props := "不合格", v.states, "なし"
	if v.passed {
		mark = "合格"
	}
	if states == "" {
		states = "不明"
	}
	if len(v.properties) > 0 {
		props = strings.Join(v.properties, "、")
	}
	lines := []string{fmt.Sprintf("%s: %s（調べた状態の数 %s）確かめた性質: %s", v.name, mark, states, props)}
	if v.note != "" {
		lines = append(lines, "  "+v.note)
	}
	if v.broken != "" {
		lines = append(lines, "  破られた性質: "+v.broken)
	}
	if len(v.trace) > 0 {
		lines = append(lines, "", renderTrace(v.trace, v.actions), "")
	}
	return strings.Join(lines, "\n")
}

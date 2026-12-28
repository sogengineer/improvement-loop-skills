//declscope:core

package gen

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

type Contract struct {
	EntryKinds       []string `json:"entry_kinds"`
	Outcomes         []string `json:"outcomes"`
	Reasons          []string `json:"reasons"`
	EscalationCauses []string `json:"escalation_causes"`
	Instructions     []string `json:"instructions"`
	GateDecisions    []struct {
		ID      string `json:"id"`
		Outcome string `json:"outcome"`
	} `json:"gate_decisions"`
	Steps []struct {
		ID           string `json:"id"`
		Target       string `json:"target"`
		Actor        string `json:"actor"`
		Template     string `json:"template"`
		Tries        int    `json:"tries"`
		LeaseMinutes int    `json:"lease_minutes"`
		Back         string `json:"back"`
	} `json:"steps"`
}

func DecodeContract(data []byte) (Contract, error) {
	var c Contract
	if err := json.Unmarshal(data, &c); err != nil {
		return Contract{}, fmt.Errorf("契約の JSON を読めない: %w", err)
	}
	if len(c.Steps) == 0 || len(c.EntryKinds) == 0 {
		return Contract{}, fmt.Errorf("契約の JSON にステップか記録の行の種類が無い")
	}
	return c, nil
}

func code(s string) string {
	if s == "" {
		return "—"
	}
	return "`" + s + "`"
}

func list(items []string) string {
	text := ""
	for _, s := range items {
		text += "- " + code(s) + "\n"
	}
	return text
}

func Blocks(c Contract) map[string]string {
	steps := "| ステップ | 対象 | 実行者 | 雛形 | 試行 | リース（分） | 戻り先 |\n|---|---|---|---|---|---|---|\n"
	for _, s := range c.Steps {
		steps += fmt.Sprintf("| %s | %s | %s | %s | %d | %d | %s |\n", code(s.ID), code(s.Target), code(s.Actor), code(s.Template), s.Tries, s.LeaseMinutes, code(s.Back))
	}
	gates := "| 通過判定の値 | 実行の終わり方 |\n|---|---|\n"
	for _, g := range c.GateDecisions {
		gates += fmt.Sprintf("| %s | %s |\n", code(g.ID), code(g.Outcome))
	}
	return map[string]string{
		"steps": steps, "gates": gates, "entry-kinds": list(c.EntryKinds), "outcomes": list(c.Outcomes),
		"reasons": list(c.Reasons), "escalation-causes": list(c.EscalationCauses), "instructions": list(c.Instructions),
	}
}

func BlockNames() []string {
	blocks := Blocks(Contract{})
	names := make([]string, 0, len(blocks))
	for name := range blocks {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

const (
	openMark  = "<!-- gen:"
	closeMark = "<!-- /gen:"
	endMark   = " -->\n"
)

func Replace(text string, blocks map[string]string) (string, error) {
	out := ""
	rest := text
	for {
		at := strings.Index(rest, openMark)
		if at < 0 {
			return out + rest, nil
		}
		head := rest[at+len(openMark):]
		nameEnd := strings.Index(head, endMark)
		if nameEnd < 0 {
			return "", fmt.Errorf("差し込み口の開きが閉じていない（<!-- gen:名前 --> の後に改行が要る）")
		}
		name := head[:nameEnd]
		body, known := blocks[name]
		if !known {
			return "", fmt.Errorf("知らない差し込み口 gen:%s（%s）", name, strings.Join(BlockNames(), "・"))
		}
		after := head[nameEnd+len(endMark):]
		end := strings.Index(after, closeMark+name+endMark[:len(endMark)-1])
		if end < 0 {
			return "", fmt.Errorf("差し込み口 gen:%s の閉じ（<!-- /gen:%s -->）が無い", name, name)
		}
		out += rest[:at+len(openMark)+nameEnd+len(endMark)] + body
		rest = after[end:]
	}
}

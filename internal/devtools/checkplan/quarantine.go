//declscope:core

package checkplan

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	quarantineEscalate = "隔離の上限を超えるので、新しく隔離しない。検査を落としてエスカレーションする"
	dayLayout          = "2006-01-02"
	secondsPerDay      = hoursPerDay * 60 * 60
)

var quarantineFields = []string{"check", "test", "since", "request"}

type quarantineEntry struct {
	Check   string `json:"check"`
	Test    string `json:"test"`
	Since   string `json:"since"`
	Request string `json:"request"`
}

type quarantineBook struct {
	Limits struct {
		MaxEntries int `json:"max_entries"`
		MaxDays    int `json:"max_days"`
	} `json:"limits"`
	Entries []quarantineEntry `json:"entries"`
}

func dayOf(text string) (time.Time, bool) {
	day, err := time.Parse(dayLayout, text)
	return day, err == nil && day.Year() >= 1
}

func intOf(value any) (int, bool) {
	switch v := value.(type) {
	case json.Number:
		if i, err := v.Int64(); err == nil {
			return int(i), true
		}
		f, err := v.Float64()
		return int(f), err == nil
	case string:
		i, err := strconv.Atoi(strings.TrimSpace(v))
		return i, err == nil
	}
	return 0, false
}

func quarantineProblems(raw []byte, today string) []string {
	var book map[string]any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	entries, listed := []any(nil), false
	if dec.Decode(&book) == nil {
		entries, listed = book["entries"].([]any)
	}
	if !listed {
		return []string{"隔離の記録の形が読めない（limits と entries が要る）"}
	}
	limits, _ := book["limits"].(map[string]any)
	maxEntries, okEntries := intOf(limits["max_entries"])
	maxDays, okDays := intOf(limits["max_days"])
	if !okEntries || !okDays {
		return []string{"隔離の上限（limits の max_entries・max_days）が読めない"}
	}
	var found, order []string
	if len(entries) > maxEntries {
		found = append(found, fmt.Sprintf("隔離が %d 件で、上限 %d 件を超える。%s", len(entries), maxEntries, quarantineEscalate))
	}
	seen := map[string]int{}
	now, _ := dayOf(today)
	for index, raw := range entries {
		entry, ok := raw.(map[string]any)
		for _, key := range quarantineFields {
			if text, isText := entry[key].(string); !isText || text == "" {
				ok = false
			}
		}
		if !ok {
			found = append(found, fmt.Sprintf("%d 件目の形が読めない（%s が要る）", index+1, strings.Join(quarantineFields, "・")))
			continue
		}
		test, since := entry["test"].(string), entry["since"].(string)
		day, valid := dayOf(since)
		age := int((now.Unix() - day.Unix()) / secondsPerDay)
		switch {
		case !valid || day.After(now):
			found = append(found, fmt.Sprintf("%s: 隔離した日 %s が読めないか、今日より後", test, since))
		case age > maxDays:
			found = append(found, fmt.Sprintf("%s: 隔離から %d 日で、上限 %d 日を過ぎた。%s", test, age, maxDays, quarantineEscalate))
		}
		if seen[test] == 0 {
			order = append(order, test)
		}
		seen[test]++
	}
	for _, test := range order {
		if seen[test] > 1 {
			found = append(found, fmt.Sprintf("%s: 同じテストが %d 件ある", test, seen[test]))
		}
	}
	return found
}

func quarantineAdd(raw []byte, add quarantineEntry, today string) (out []byte, note string, ok bool) {
	if current := quarantineProblems(raw, today); len(current) > 0 {
		return nil, "今の隔離の記録に問題があるので足さない: " + strings.Join(current, "／"), false
	}
	var book quarantineBook
	if err := json.Unmarshal(raw, &book); err != nil {
		return nil, "隔離の記録を読めない: " + err.Error(), false
	}
	for _, e := range book.Entries {
		if e.Test == add.Test {
			return nil, add.Test + " は隔離中（足さない）", true
		}
	}
	book.Entries = append(book.Entries, add)
	out, err := json.MarshalIndent(book, "", "  ")
	if err != nil {
		return nil, err.Error(), false
	}
	out = append(out, '\n')
	if over := quarantineProblems(out, today); len(over) > 0 {
		return nil, strings.Join(over, "／"), false
	}
	return out, fmt.Sprintf("%s を隔離した（%s）", add.Test, add.Since), true
}

func saveQuarantine(path string, body []byte) error {
	tmp := fmt.Sprintf("%s.%d.tmp", path, os.Getpid())
	if err := os.WriteFile(tmp, body, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func sameTreeFailures(runs []runRecord) string {
	sorted := append([]runRecord(nil), runs...)
	sort.SliceStable(sorted, func(i, j int) bool { return textOf(sorted[i]["started"], "") < textOf(sorted[j]["started"], "") })
	failed := map[[2]string]string{}
	var lines []string
	for _, r := range sorted {
		trees, ok := r["trees"].(map[string]any)
		canon, err := json.Marshal(trees)
		if !ok || len(trees) == 0 || err != nil {
			continue
		}
		items, _ := r["checks"].([]any)
		for _, raw := range items {
			row, _ := raw.(map[string]any)
			k := [2]string{textOf(row["check"], "None"), string(canon)}
			switch first, seen := failed[k]; {
			case row == nil:
			case row["result"] == resultFail && !seen:
				failed[k] = textOf(r["started"], "")
			case (row["result"] == resultRan || row["result"] == resultPart) && seen:
				lines = append(lines, fmt.Sprintf("- %s: 同じ木（%s）で %s に落ち、%s に通った", k[0], firstRunes(textOf(trees["work"], ""), shortRevision), first, textOf(r["started"], "")))
				delete(failed, k)
			}
		}
	}
	if len(lines) == 0 {
		return "同じ木で落ちて通った検査は無い"
	}
	return strings.Join(lines, "\n")
}

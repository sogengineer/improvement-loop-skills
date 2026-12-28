//declscope:core

package propertyguard

import (
	"encoding/json"
	"errors"
	"sort"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/hooks/hookio"
)

func readOld(path string) (string, bool, error) {
	text, err := hookio.ReadText(path)
	if errors.Is(err, hookio.ErrNotUTF8) {
		return "", false, hookio.Fail("%s を UTF-8 として読めない", path)
	}
	return text, err == nil, nil
}

func newContent(tool string, input map[string]any, old string, hasOld bool) (any, bool, error) {
	if tool == "Write" {
		return hookio.Get(input, "content", ""), true, nil
	}
	var edits any = []any{input}
	if tool == "MultiEdit" {
		edits = hookio.Get(input, "edits", nil)
	}
	list, isList := edits.([]any)
	if !hasOld || !isList {
		return nil, false, nil
	}
	content := old
	for _, e := range list {
		next, ok, err := applyEdit(content, e)
		if err != nil || !ok {
			return nil, false, err
		}
		content = next
	}
	return content, true, nil
}

func applyEdit(content string, e any) (string, bool, error) {
	edit, err := hookio.MustDict(e)
	if err != nil {
		return "", false, err
	}
	before, err := hookio.Str(hookio.Get(edit, "old_string", ""))
	if err != nil {
		return "", false, err
	}
	after := hookio.Get(edit, "new_string", "")
	if !strings.Contains(content, before) {
		return "", false, nil
	}
	afterText, err := hookio.Str(after)
	if err != nil {
		return "", false, err
	}
	if hookio.Truthy(hookio.Get(edit, "replace_all", nil)) {
		return strings.ReplaceAll(content, before, afterText), true, nil
	}
	return strings.Replace(content, before, afterText, 1), true, nil
}

func onlyAdditions(old, new any) bool {
	if o, ok := old.(map[string]any); ok {
		if n, ok := new.(map[string]any); ok {
			for key, value := range o {
				nv, has := n[key]
				if !has || !onlyAdditions(value, nv) {
					return false
				}
			}
			return true
		}
	}
	if o, ok := old.([]any); ok {
		if n, ok := new.([]any); ok {
			if len(o) > 0 && allHaveID(o) {
				for _, item := range o {
					id := item.(map[string]any)["id"]
					count, present := 0, false
					for _, x := range n {
						if xm, ok := x.(map[string]any); ok && hookio.Equal(hookio.Get(xm, "id", nil), id) {
							count++
						}
						if hookio.Equal(x, item) {
							present = true
						}
					}
					if count != 1 || !present {
						return false
					}
				}
				return true
			}
			if len(n) < len(o) {
				return false
			}
			for i := range o {
				if !hookio.Equal(o[i], n[i]) {
					return false
				}
			}
			return true
		}
	}
	return hookio.Equal(old, new)
}

func allHaveID(list []any) bool {
	for _, item := range list {
		m, ok := item.(map[string]any)
		if !ok {
			return false
		}
		if _, has := m["id"]; !has {
			return false
		}
	}
	return true
}

func ledgerReason(oldText string, hasOld bool, newText any) (string, error) {
	text, err := hookio.Str(newText)
	if err != nil {
		return "", err
	}
	newValue, ok := hookio.Load([]byte(text))
	if !ok {
		return "台帳が JSON として読めなくなる変更は断る", nil
	}
	if !hasOld {
		return "", nil
	}
	oldValue, ok := hookio.Load([]byte(oldText))
	if !ok {
		return "今の台帳が読めないので、固定の一覧で断る", nil
	}
	if !onlyAdditions(oldValue, newValue) {
		return "台帳は新しい記載の追加だけを許す。既存の記載の変更・削除（claim・test・kind・guards・min_cases・origin を含む）は断る", nil
	}
	return "", nil
}

func isRequired(v any) bool {
	for _, id := range requiredChecks {
		if hookio.Equal(v, id) {
			return true
		}
	}
	return false
}

// WHY: 表が辞書でないときは空を返す。前にあった鍵が全部消えた扱いになり、変更が断られる
func required(plan any) (map[string]any, error) {
	part := map[string]any{}
	p, ok := plan.(map[string]any)
	if !ok {
		return part, nil
	}
	checks := hookio.Get(p, "checks", []any{})
	switch checks.(type) {
	case nil, bool, json.Number:
		return nil, hookio.Fail("checks が並びでない")
	}
	list, _ := checks.([]any)
	for _, c := range list {
		if cm, ok := c.(map[string]any); ok && isRequired(hookio.Get(cm, "id", nil)) {
			kept := map[string]any{}
			for k, v := range cm {
				if k != "label" {
					kept[k] = v
				}
			}
			part["c:"+hookio.PyStr(cm["id"])] = kept
		}
	}
	table, _ := p["table"].(map[string]any)
	for g, entries := range table {
		switch x := entries.(type) {
		case string:
			part["g:"+g] = []any{}
			if x == "all" {
				part["g:"+g] = "all"
			}
		case []any:
			kept := []any{}
			for _, e := range x {
				id := e
				if m, ok := e.(map[string]any); ok {
					id = m["check"]
				}
				if isRequired(id) {
					kept = append(kept, e)
				}
			}
			part["g:"+g] = kept
		}
	}
	return part, nil
}

func planChangesRequired(before, after map[string]any) bool {
	for key, value := range before {
		if got, ok := after[key]; !ok || !hookio.Equal(got, value) {
			return true
		}
	}
	return false
}

func tlaStrip(text string) string {
	for {
		cut := tlaBlock.ReplaceAllString(text, "")
		if cut == text {
			break
		}
		text = cut
	}
	return tlaLine.ReplaceAllString(text, "")
}

func tlaDefinitions(text string) map[[2]string]int {
	found := map[[2]string]int{}
	name, inDef := "", false
	var body []string
	for _, line := range append(hookio.SplitLines(tlaStrip(text)), "====") {
		start := tlaStart.FindStringSubmatch(line)
		if start != nil || tlaBreak.MatchString(line) {
			if inDef {
				found[[2]string{name, strings.Join(hookio.Fields(strings.Join(body, " ")), " ")}]++
			}
			if start != nil {
				name, inDef, body = start[1], true, []string{start[2]}
			} else {
				name, inDef, body = "", false, nil
			}
		} else if inDef {
			body = append(body, line)
		}
	}
	return found
}

func tlaReason(oldText, newText string) string {
	before, after := tlaDefinitions(oldText), tlaDefinitions(newText)
	var names []string
	for key, count := range before {
		if count > after[key] {
			names = append(names, key[0])
		}
	}
	if len(names) == 0 {
		return ""
	}
	sort.Strings(names)
	return "既存の定義 " + strings.Join(names, ", ") + " の本文の変更・削除は断る（新しい定義の追加だけ許す）"
}

type section struct {
	keyword string
	tokens  []string
}

func cfgSections(text string) []section {
	var sections []section
	for _, token := range hookio.Fields(tlaStrip(text)) {
		switch {
		case cfgKeywords[token]:
			sections = append(sections, section{keyword: token})
		case len(sections) > 0:
			sections[len(sections)-1].tokens = append(sections[len(sections)-1].tokens, token)
		default:
			sections = append(sections, section{tokens: []string{token}})
		}
	}
	return sections
}

func checkedPairs(sections []section) map[[2]string]int {
	pairs := map[[2]string]int{}
	for _, s := range sections {
		if cfgChecked[s.keyword] {
			for _, name := range s.tokens {
				pairs[[2]string{s.keyword, name}]++
			}
		}
	}
	return pairs
}

func unchecked(sections []section) []section {
	var out []section
	for _, s := range sections {
		if !cfgChecked[s.keyword] {
			out = append(out, s)
		}
	}
	return out
}

func sameSections(a, b []section) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].keyword != b[i].keyword || strings.Join(a[i].tokens, " ") != strings.Join(b[i].tokens, " ") ||
			len(a[i].tokens) != len(b[i].tokens) {
			return false
		}
	}
	return true
}

func cfgReason(oldText string, hasOld bool, newValue any) (string, error) {
	newText, err := hookio.Str(newValue)
	if err != nil {
		return "", err
	}
	oldLines := map[string]bool{}
	if hasOld {
		for _, line := range hookio.SplitLines(oldText) {
			oldLines[line] = true
		}
	}
	for _, line := range hookio.SplitLines(newText) {
		if deadlockOff.MatchString(line) && !oldLines[line] {
			return "CHECK_DEADLOCK FALSE の追加は断る（行き止まりの検査を外すと、止まる状態を見逃す）", nil
		}
	}
	if !hasOld {
		return "", nil
	}
	before, after := cfgSections(oldText), cfgSections(newText)
	have := checkedPairs(after)
	for key, count := range checkedPairs(before) {
		if count > have[key] {
			return "既存の性質（INVARIANT・PROPERTY）の名の変更・削除は断る", nil
		}
	}
	if !sameSections(unchecked(before), unchecked(after)) {
		return "INVARIANT・PROPERTY の行への名前の追加だけ許す（CONSTRAINT・SYMMETRY・定数・既存の指定の変更や追加は断る）", nil
	}
	return "", nil
}

//declscope:core
//declscope:shared

package reply

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

//declscope:private
type kind int

const (
	kindText kind = iota
	kindWords
	kindInt
	kindBool
	kindEnum
	kindList
	//declscope:private
	kindObject
)

const (
	shortMax = 100
	longMax  = 400
	//declscope:private
	showMax = 40
)

type node struct {
	kind   kind
	max    int
	hint   string
	values []string
	item   *node
	fields []field
	//declscope:private
	uniqueBy string
}

type field struct {
	key      string
	shape    node
	optional bool
	engine   bool
}

func prose(max int) node                { return node{kind: kindText, max: max} }
func loose(max int) node                { return node{kind: kindWords, max: max} }
func number() node                      { return node{kind: kindInt} }
func flag() node                        { return node{kind: kindBool} }
func oneOf(values ...string) node       { return node{kind: kindEnum, values: values} }
func listOf(item node) node             { return node{kind: kindList, item: &item} }
func object(fields ...field) node       { return node{kind: kindObject, fields: fields} }
func required(key string, n node) field { return field{key: key, shape: n} }
func optional(key string, n node) field { return field{key: key, shape: n, optional: true} }
func collected(key string, n node) field {
	return field{key: key, shape: n, optional: true, engine: true}
}

func listOfObjects(uniqueBy string, fields ...field) node {
	n := listOf(object(fields...))
	n.uniqueBy = uniqueBy
	return n
}

//declscope:private
func show(v any) string {
	raw, err := json.Marshal(v)
	if err != nil {
		return "?"
	}
	s := string(raw)
	if utf8.RuneCountInString(s) > showMax {
		return string([]rune(s)[:showMax]) + "…"
	}
	return s
}

//declscope:private
func listed(words []string, by message.Text) message.Text {
	return message.Rendered(strings.Join(words, by.In(message.Japanese)), strings.Join(words, by.In(message.English)))
}

//declscope:private
func isNothing(v any) bool { return v == nil }

// WHY: 問題の文を足すだけ。形が合わない所があっても止めず、直す所を全部返す（差し戻しの1回で直しきれるように）
func (n node) check(v any, path string, problems *[]message.Text) {
	switch n.kind {
	case kindText, kindWords:
		n.checkText(v, path, problems)
	case kindInt:
		if num, ok := v.(json.Number); !ok || strings.ContainsAny(num.String(), ".eE") {
			*problems = append(*problems, message.New("%s は整数にする（返答は %s）", "%s must be an integer (the reply has %s)", path, show(v)))
		}
	case kindBool:
		if _, ok := v.(bool); !ok {
			*problems = append(*problems, message.New("%s は true か false にする（返答は %s）", "%s must be true or false (the reply has %s)", path, show(v)))
		}
	case kindEnum:
		if s, ok := v.(string); !ok || !slices.Contains(n.values, s) {
			*problems = append(*problems, message.New("%s は %s のどれか（返答は %s）", "%s must be one of %s (the reply has %s)", path, listed(n.values, message.New("／", ", ")), show(v)))
		}
	case kindList:
		n.checkList(v, path, problems)
	case kindObject:
		n.checkObject(v, path, problems)
	}
}

// WHY: 字数は目安。超えただけで断ると、返答の中身（レビューの指摘ほか）が丸ごと失われる
//
//declscope:private
func (n node) checkText(v any, path string, problems *[]message.Text) {
	s, ok := v.(string)
	switch {
	case !ok:
		*problems = append(*problems, message.New("%s は文字列にする（返答は %s）", "%s must be a string (the reply has %s)", path, show(v)))
	case n.kind == kindText && strings.TrimSpace(s) == "":
		*problems = append(*problems, message.New("%s が空", "%s is empty", path))
	}
}

//declscope:private
func (n node) checkList(v any, path string, problems *[]message.Text) {
	elements, ok := v.([]any)
	if !ok {
		*problems = append(*problems, message.New("%s は配列にする", "%s must be an array", path))
		return
	}
	for i, element := range elements {
		n.item.check(element, fmt.Sprintf("%s[%d]", path, i), problems)
	}
	if n.uniqueBy != "" {
		if dupes := duplicates(elements, n.uniqueBy); len(dupes) > 0 {
			*problems = append(*problems, message.New("%s の %s が重複: %s", "%[1]s has duplicate %[2]s: %[3]s", path, n.uniqueBy, listed(dupes, message.New("・", ", "))))
		}
	}
}

//declscope:private
func duplicates(elements []any, key string) []string {
	seen := map[string]int{}
	for _, element := range elements {
		if row, ok := element.(map[string]any); ok {
			if id, isText := row[key].(string); isText {
				seen[id]++
			}
		}
	}
	var out []string
	for id, count := range seen {
		if count > 1 {
			out = append(out, id)
		}
	}
	sort.Strings(out)
	return out
}

//declscope:private
func (n node) checkObject(v any, path string, problems *[]message.Text) {
	row, ok := v.(map[string]any)
	if !ok {
		*problems = append(*problems, message.New("%s はオブジェクトにする", "%s must be an object", path))
		return
	}
	known := map[string]bool{}
	for _, f := range n.fields {
		known[f.key] = true
	}
	var unknown []string
	for key := range row {
		if !known[key] {
			unknown = append(unknown, key)
		}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		*problems = append(*problems, message.New("%s に契約に無いキー %s がある", "%s has keys that are not in the contract: %s", path, listed(unknown, message.New("・", ", "))))
	}
	for _, f := range n.fields {
		value, present := row[f.key]
		if !present || isNothing(value) {
			if !f.optional {
				*problems = append(*problems, message.New("%s.%s が無い", "%s.%s is missing", path, f.key))
			}
			continue
		}
		f.shape.check(value, path+"."+f.key, problems)
	}
}

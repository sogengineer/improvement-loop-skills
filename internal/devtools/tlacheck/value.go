//declscope:core

package tlacheck

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type kind int

const (
	kindText kind = iota
	kindNumber
	kindFlag
	kindMap
	kindList
)

type value struct {
	kind  kind
	text  string
	flag  bool
	keys  []string
	items []value
}

var (
	tokenPattern = regexp.MustCompile(`:>|@@|\|->|<<|>>|"(?:[^"\\]|\\.)*"|-?\d+|[A-Za-z_][A-Za-z0-9_]*|\S`)
	wordPattern  = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	numberOnly   = regexp.MustCompile(`^-?\d+$`)
)

type reader struct {
	tokens []string
	pos    int
}

func (r *reader) peek() string {
	if r.pos < len(r.tokens) {
		return r.tokens[r.pos]
	}
	return ""
}

func (r *reader) take() (string, error) {
	if r.pos >= len(r.tokens) {
		return "", fmt.Errorf("値が途中で終わった")
	}
	r.pos++
	return r.tokens[r.pos-1], nil
}

func (r *reader) read() (value, error) {
	token, err := r.take()
	if err != nil {
		return value{}, err
	}
	switch {
	case strings.HasPrefix(token, `"`):
		text, err := strconv.Unquote(token)
		return value{kind: kindText, text: text}, err
	case numberOnly.MatchString(token):
		return value{kind: kindNumber, text: token}, nil
	case token == "TRUE" || token == "FALSE":
		return value{kind: kindFlag, flag: token == "TRUE"}, nil
	case wordPattern.MatchString(token) && (r.peek() == ":>" || r.peek() == "@@" || r.peek() == ")"):
		return value{kind: kindText, text: token}, nil
	case token == "[":
		return r.readItems("]", ",", kindMap)
	case token == "(":
		return r.readItems(")", "@@", kindMap)
	case token == "{":
		return r.readItems("}", ",", kindList)
	case token == "<<":
		return r.readItems(">>", ",", kindList)
	}
	return value{}, fmt.Errorf("読めない値: %s", token)
}

func (r *reader) readItems(end, sep string, k kind) (value, error) {
	out := value{kind: k}
	for r.peek() != end {
		if k == kindMap {
			key := value{kind: kindText}
			var err error
			if end == "]" {
				key.text, err = r.take()
			} else {
				key, err = r.read()
			}
			if err == nil {
				_, err = r.take()
			}
			if err != nil {
				return value{}, err
			}
			out.keys = append(out.keys, key.keyText())
		}
		element, err := r.read()
		if err != nil {
			return value{}, err
		}
		out.items = append(out.items, element)
		if r.peek() == sep {
			r.pos++
		}
		if r.pos >= len(r.tokens) {
			return value{}, fmt.Errorf("%s が無い", end)
		}
	}
	r.pos++
	if end == "}" {
		sort.SliceStable(out.items, func(i, j int) bool { return out.items[i].dump(true) < out.items[j].dump(true) })
	}
	return out, nil
}

func (v value) keyText() string {
	switch v.kind {
	case kindText, kindNumber:
		return v.text
	case kindFlag:
		return map[bool]string{true: "True", false: "False"}[v.flag]
	}
	return v.dump(false)
}

func jsonText(text string) string {
	escapes := map[rune]string{'"': `\"`, '\\': `\\`, '\n': `\n`, '\r': `\r`, '\t': `\t`}
	out := `"`
	for _, r := range text {
		switch escaped, ok := escapes[r]; {
		case ok:
			out += escaped
		case r < ' ':
			out += fmt.Sprintf(`\u%04x`, r)
		default:
			out += string(r)
		}
	}
	return out + `"`
}

func (v value) dump(spaced bool) string {
	comma, colon := ",", ":"
	if spaced {
		comma, colon = ", ", ": "
	}
	switch v.kind {
	case kindText:
		return jsonText(v.text)
	case kindNumber:
		return v.text
	case kindFlag:
		return map[bool]string{true: "true", false: "false"}[v.flag]
	}
	parts := make([]string, len(v.items))
	for i, element := range v.items {
		parts[i] = element.dump(spaced)
		if v.kind == kindMap {
			parts[i] = jsonText(v.keys[i]) + colon + parts[i]
		}
	}
	if v.kind == kindMap {
		return "{" + strings.Join(parts, comma) + "}"
	}
	return "[" + strings.Join(parts, comma) + "]"
}

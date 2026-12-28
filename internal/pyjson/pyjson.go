package pyjson

import (
	"fmt"
	"unicode/utf8"
)

type Member struct {
	Key   string
	Value any
}

// WHY: Go の map は順を持たないので、Python の dict と同じ順で書き出すには順を持つ型が要る
type Object []Member

// WHY: encoding/json は U+2028・U+2029 を逃がし「,」「:」の後に空白を入れないので、出力の字がずれる
func Marshal(v any) ([]byte, error) {
	return appendValue(nil, v)
}

func appendValue(out []byte, v any) ([]byte, error) {
	switch x := v.(type) {
	case string:
		return appendString(out, x), nil
	case Object:
		return appendObject(out, x)
	}
	return nil, fmt.Errorf("pyjson: 書けない型 %T", v)
}

func appendObject(out []byte, obj Object) ([]byte, error) {
	out = append(out, '{')
	for i, m := range obj {
		if i > 0 {
			out = append(out, ", "...)
		}
		out = append(appendString(out, m.Key), ": "...)
		var err error
		if out, err = appendValue(out, m.Value); err != nil {
			return nil, err
		}
	}
	return append(out, '}'), nil
}

func appendString(out []byte, s string) []byte {
	out = append(out, '"')
	for _, r := range s {
		switch r {
		case '"':
			out = append(out, `\"`...)
		case '\\':
			out = append(out, `\\`...)
		case '\n':
			out = append(out, `\n`...)
		case '\r':
			out = append(out, `\r`...)
		case '\t':
			out = append(out, `\t`...)
		case '\b':
			out = append(out, `\b`...)
		case '\f':
			out = append(out, `\f`...)
		default:
			if r < 0x20 {
				out = append(out, fmt.Sprintf(`\u%04x`, r)...)
			} else {
				out = utf8.AppendRune(out, r)
			}
		}
	}
	return append(out, '"')
}

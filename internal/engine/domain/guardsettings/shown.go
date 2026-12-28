//declscope:core

package guardsettings

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// WHY: fmt の表示では文字列の "0" と数の 0 が見分けられないので、JSON の書き方で見せる
func Shown(v any) string {
	switch x := v.(type) {
	case nil:
		return "null"
	case string:
		return shownText(x)
	case bool:
		return strconv.FormatBool(x)
	case float64:
		return strconv.FormatFloat(x, 'g', -1, 64)
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		items := make([]string, len(keys))
		for i, k := range keys {
			items[i] = shownText(k) + ":" + Shown(x[k])
		}
		return "{" + strings.Join(items, ",") + "}"
	case []any:
		items := make([]string, len(x))
		for i, e := range x {
			items[i] = Shown(e)
		}
		return "[" + strings.Join(items, ",") + "]"
	}
	return fmt.Sprint(v)
}

func shownText(s string) string {
	out := []byte{'"'}
	for _, c := range s {
		switch {
		case c == '"' || c == '\\':
			out = append(out, '\\', byte(c))
		case c == '\n':
			out = append(out, `\n`...)
		case c == '\r':
			out = append(out, `\r`...)
		case c == '\t':
			out = append(out, `\t`...)
		case unicode.IsControl(c) && c < ' ':
			out = append(out, fmt.Sprintf(`\u%04x`, c)...)
		default:
			out = append(out, string(c)...)
		}
	}
	return string(append(out, '"'))
}

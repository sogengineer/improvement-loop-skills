//declscope:core

// WHY: 型付きの構造体に読むと欄の型違いを黙って通すので、any で読み整数は json.Number で受ける
package ledger

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

type Record = map[string]any

const (
	ledgerDir     = "tools/property-ledger"
	mutantDir     = "tools/property-ledger/mutants"
	retiredRel    = "retired.json"
	engineTestDir = "skills/improvement-loop/loopctl/tests/"
	engineDir     = "skills/improvement-loop/loopctl"
)

var intForm = regexp.MustCompile(`^-?[0-9]+$`)

func decodeJSON(text string) (any, error) {
	dec := json.NewDecoder(strings.NewReader(text))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, fmt.Errorf("json として読めない: %w", err)
	}
	if dec.More() {
		return nil, fmt.Errorf("json の後ろに余分な字がある")
	}
	return v, nil
}

func str(v any) (string, bool) {
	s, ok := v.(string)
	return s, ok
}

func text(v any) bool {
	s, ok := v.(string)
	return ok && strings.TrimSpace(s) != ""
}

func intOf(v any) (int64, bool) {
	n, ok := v.(json.Number)
	if !ok || !intForm.MatchString(string(n)) {
		return 0, false
	}
	i, err := n.Int64()
	return i, err == nil
}

func isCount(v any) bool {
	i, ok := intOf(v)
	return ok && i >= 1
}

func pyText(v any) string {
	switch x := v.(type) {
	case nil:
		return "None"
	case bool:
		if x {
			return "True"
		}
		return "False"
	case json.Number:
		return string(x)
	case string:
		return x
	}
	data, _ := json.Marshal(v) // WHY: 表示だけに使う。直せない値は JSON の形で出す
	return string(data)
}

func list(v any) ([]any, bool) {
	l, ok := v.([]any)
	return l, ok
}

func strList(v any) ([]string, bool) {
	l, ok := v.([]any)
	if !ok {
		return nil, false
	}
	out := make([]string, 0, len(l))
	for _, x := range l {
		s, ok := x.(string)
		if !ok {
			return nil, false
		}
		out = append(out, s)
	}
	return out, true
}

func sortedKeys(r Record) []string {
	keys := make([]string, 0, len(r))
	for k := range r {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func sameKeys(r Record, fields []string) bool {
	want := append([]string(nil), fields...)
	sort.Strings(want)
	return strings.Join(sortedKeys(r), "\x00") == strings.Join(want, "\x00")
}

func realpath(p string) string {
	if real, err := filepath.EvalSymlinks(p); err == nil {
		return real
	}
	parent := filepath.Dir(p)
	if parent == p {
		return p
	}
	return filepath.Join(realpath(parent), filepath.Base(p))
}

func badRel(root string, rel any) string {
	s, ok := rel.(string)
	if !ok || strings.TrimSpace(s) == "" {
		return "パスは空でない文字列にする"
	}
	if filepath.IsAbs(s) || containsDotDot(s) {
		return fmt.Sprintf("パスはリポジトリの中の相対パスだけ（%s）", s)
	}
	if !inside(root, s) {
		return fmt.Sprintf("パスがシンボリックリンクでリポジトリの外へ出る（%s）", s)
	}
	return ""
}

func containsDotDot(s string) bool {
	for _, part := range strings.Split(strings.ReplaceAll(s, "\\", "/"), "/") {
		if part == ".." {
			return true
		}
	}
	return false
}

func inside(base, rel string) bool {
	realBase := realpath(base)
	real := realpath(filepath.Join(base, rel))
	return real == realBase || strings.HasPrefix(real, realBase+string(os.PathSeparator))
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func readText(root, rel string) (string, bool) {
	data, err := os.ReadFile(filepath.Join(root, rel))
	return string(data), err == nil
}

func removeAll(path string) {
	_ = os.RemoveAll(path) // WHY: 一時のフォルダの片付けで、消せなくても判定には響かない
}

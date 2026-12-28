//declscope:core

package hookio

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"os"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/sogengineer/improvement-loop-skills/internal/pyjson"
)

type Env map[string]string

func OSEnv() Env {
	env := Env{}
	for _, kv := range os.Environ() {
		if k, v, ok := strings.Cut(kv, "="); ok {
			env[k] = v
		}
	}
	return env
}

type Hook func(stdin []byte, env Env, stdout, stderr io.Writer) (int, error)

type Crash struct{ Reason string }

func (c Crash) Error() string { return c.Reason }

func Fail(format string, args ...any) error {
	return Crash{Reason: fmt.Sprintf(format, args...)}
}

func Report(stderr io.Writer, name string, err error) int {
	_, _ = fmt.Fprintf(stderr, "%s: 入力を扱えずに止まった（%s）\n", name, err.Error()) // WHY: 標準エラーに書けないときは終了コードだけで伝える
	return 1
}

func Run(name string, hook Hook, stdin io.Reader, env Env, stdout, stderr io.Writer) (code int) {
	data, err := io.ReadAll(stdin)
	if err != nil {
		data = nil
	}
	defer func() {
		if r := recover(); r != nil {
			code = Report(stderr, name, fmt.Errorf("%v", r))
		}
	}()
	code, err = hook(data, env, stdout, stderr)
	if err != nil {
		return Report(stderr, name, err)
	}
	return code
}

func Load(data []byte) (any, bool) {
	if !utf8.Valid(data) {
		return nil, false
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, false
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, false
	}
	return v, true
}

func Print(w io.Writer, v any) error {
	out, err := pyjson.Marshal(v)
	if err != nil {
		return Fail("書き出せない: %v", err)
	}
	_, _ = w.Write(append(out, '\n')) // WHY: 標準出力が閉じていれば判定を渡す先が無い
	return nil
}

func Output(event pyjson.Object) pyjson.Object {
	return pyjson.Object{{Key: "hookSpecificOutput", Value: event}}
}

func Deny(reason string) pyjson.Object {
	return Output(pyjson.Object{
		{Key: "hookEventName", Value: "PreToolUse"},
		{Key: "permissionDecision", Value: "deny"},
		{Key: "permissionDecisionReason", Value: reason},
	})
}

func Context(text string) pyjson.Object {
	return Output(pyjson.Object{{Key: "hookEventName", Value: "PreToolUse"}, {Key: "additionalContext", Value: text}})
}

func MustDict(v any) (map[string]any, error) {
	m, ok := v.(map[string]any)
	if !ok {
		return nil, Fail("辞書でない値 %T に .get を呼んだ", v)
	}
	return m, nil
}

func Get(m map[string]any, key string, def any) any {
	if v, ok := m[key]; ok {
		return v
	}
	return def
}

func Truthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case string:
		return x != ""
	case json.Number:
		f, ok := new(big.Float).SetString(string(x))
		return !ok || f.Sign() != 0
	case []any:
		return len(x) > 0
	case map[string]any:
		return len(x) > 0
	}
	return true
}

func Or(values ...any) any {
	for _, v := range values[:len(values)-1] {
		if Truthy(v) {
			return v
		}
	}
	return values[len(values)-1]
}

func Str(v any) (string, error) {
	s, ok := v.(string)
	if !ok {
		return "", Fail("文字列でない値 %T を文字列として使った", v)
	}
	return s, nil
}

func number(v any) (*big.Float, bool) {
	switch x := v.(type) {
	case bool:
		if x {
			return big.NewFloat(1), true
		}
		return big.NewFloat(0), true
	case json.Number:
		f, ok := new(big.Float).SetPrec(2048).SetString(string(x))
		return f, ok
	}
	return nil, false
}

// WHY: 字や型で比べると、1 と 1.0、true と 1 のように書き方だけ違う値を変更と見て断る
func Equal(a, b any) bool {
	if fa, ok := number(a); ok {
		fb, ok := number(b)
		return ok && fa.Cmp(fb) == 0
	}
	switch x := a.(type) {
	case nil:
		return b == nil
	case string:
		y, ok := b.(string)
		return ok && x == y
	case []any:
		y, ok := b.([]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for i := range x {
			if !Equal(x[i], y[i]) {
				return false
			}
		}
		return true
	case map[string]any:
		y, ok := b.(map[string]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for k, v := range x {
			w, ok := y[k]
			if !ok || !Equal(v, w) {
				return false
			}
		}
		return true
	}
	return false
}
func PyStr(v any) string {
	switch x := v.(type) {
	case nil:
		return "None"
	case bool:
		if x {
			return "True"
		}
		return "False"
	case string:
		return x
	case json.Number:
		return string(x)
	}
	return fmt.Sprint(v)
}

// WHY: 読めない書き方を黙って無視すると、決まりを渡さないまま編集が通るので、編集を断って設定を直させる
func PathPattern(env Env, key string, fallback *regexp.Regexp) (*regexp.Regexp, string) {
	configured := env[key]
	if configured == "" {
		return fallback, ""
	}
	re, err := regexp.Compile(configured)
	if err != nil {
		return nil, fmt.Sprintf("設定 %s の値 `%s` を、フックが正規表現として読めないので、この編集を止めた。"+
			"先読み・後読み・\\Z・(?#…) のような書き方を使わずに、設定の値を直す（例: `\\.(ts|go)$`）", key, configured)
	}
	return re, ""
}

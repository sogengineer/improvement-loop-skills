package pyjson

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"testing"
)

var samples = []struct {
	name  string
	value any
}{
	{"日本語と<>&", Object{{"名前", "値"}, {"a<b>&c", "x<y>&z"}, {"絵文字", "😀"}}},
	{"入れ子", Object{{"z", Object{{"k", "v"}, {"l", Object{}}}}, {"a", Object{}}}},
	{"空のオブジェクト", Object{}},
	{"制御文字と逃がす字", "\x00\x01\x1f\x7f  tab\t nl\n quote\" back\\ \b\f\r /"},
	{"キーの並び", Object{{"b", "1"}, {"B", "2"}, {"あ", "3"}, {"a", "4"}, {"😀", "5"}, {"ｚ", "6"}, {"", "7"}}},
}

func pythonLiteral(t *testing.T, v any) string {
	switch x := v.(type) {
	case string:
		quoted, err := json.Marshal(x)
		if err != nil {
			t.Fatalf("見本の字を書けない: %v", err)
		}
		return string(quoted)
	case Object:
		parts := make([]string, 0, len(x))
		for _, m := range x {
			parts = append(parts, pythonLiteral(t, m.Key)+": "+pythonLiteral(t, m.Value))
		}
		return "{" + strings.Join(parts, ", ") + "}"
	}
	t.Fatalf("見本の型 %T を Python の字にできない", v)
	return ""
}

func pythonDumps(t *testing.T) map[string]string {
	t.Helper()
	lines := make([]string, 0, 2+len(samples)+1)
	lines = append(lines, "import json, sys", "out = {}")
	for _, s := range samples {
		lines = append(lines, fmt.Sprintf("out[%s] = json.dumps(%s, ensure_ascii=False)", pythonLiteral(t, s.name), pythonLiteral(t, s.value)))
	}
	lines = append(lines, "sys.stdout.write(json.dumps(out))")
	raw, err := exec.Command("python3", "-I", "-c", strings.Join(lines, "\n")).Output()
	if err != nil {
		t.Fatalf("見本を出す python3 が動かない（開発の側には python3 が要る）: %v", err)
	}
	var got map[string]string
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("python3 の出力を読めない: %v", err)
	}
	return got
}

func TestTheWriterMatchesPythonJSONDumps(t *testing.T) {
	want := pythonDumps(t)
	for _, s := range samples {
		got, err := Marshal(s.value)
		if err != nil {
			t.Errorf("%s: %v", s.name, err)
			continue
		}
		if string(got) != want[s.name] {
			t.Errorf("%s の字が Python と違う\n Go:     %s\n Python: %s", s.name, got, want[s.name])
		}
	}
}

func TestAnUnknownTypeIsRefused(t *testing.T) {
	for _, v := range []any{struct{}{}, map[string]any{}, Object{{"k", 1}}} {
		if _, err := Marshal(v); err == nil {
			t.Fatalf("書けない型を黙って書いた: %v", v)
		}
	}
}

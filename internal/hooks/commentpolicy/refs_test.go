package commentpolicy_test

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/hooks/commentpolicy"
	"github.com/sogengineer/improvement-loop-skills/internal/hooks/hookio"
)

func TestLabelsDirectivesAndJoinedLinesAreReportedLikeTheGoLint(t *testing.T) {
	data, err := os.ReadFile("../../../tools/gorules/testdata/comment-why/samples.json")
	if err != nil {
		t.Fatal(err)
	}
	var samples struct{ Stopped, Passed, QuietFiles, ReportedFiles []string }
	if err := json.Unmarshal(data, &samples); err != nil || len(samples.Stopped) == 0 || len(samples.Passed) == 0 ||
		len(samples.QuietFiles) == 0 || len(samples.ReportedFiles) == 0 {
		t.Fatalf("見本が読めないか空: %v", err)
	}
	warned := func(path, content string) bool {
		input, err := json.Marshal(map[string]any{"tool_input": map[string]any{"file_path": path, "content": content}})
		if err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		if _, err := commentpolicy.Main(input, hookio.Env{}, &out, &out); err != nil {
			t.Fatal(err)
		}
		return strings.Contains(out.String(), "警告: ")
	}
	for _, reason := range samples.Stopped {
		for path, line := range map[string]string{"a.go": "// WHY: " + reason, "a.py": "x = 1  # WHY: " + reason} {
			if !warned(path, line) {
				t.Errorf("%s %q を知らせない", path, line)
			}
		}
	}
	for _, reason := range samples.Passed {
		if warned("a.go", "// WHY: "+reason) {
			t.Errorf("%q を知らせた", reason)
		}
	}
	for _, text := range samples.QuietFiles {
		if warned("a.go", text) {
			t.Errorf("%q を知らせた", text)
		}
	}
	for _, text := range samples.ReportedFiles {
		if !warned("a.go", text) {
			t.Errorf("%q を知らせない", text)
		}
	}
}

func TestAPythonDocstringIsCheckedOnlyForDocumentRefsAndLength(t *testing.T) {
	cases := [][2]string{
		{`    """閉じないと子が残る（決定 V）"""`, "文書の番号「"},
		{"'''" + strings.Repeat("あ", 101) + "'''", "100字を超えるコメント"},
		{`"""子を閉じる。"""`, ""},
	}
	for _, c := range cases {
		line, want := c[0], c[1]
		input, err := json.Marshal(map[string]any{"tool_input": map[string]any{"file_path": "a.py", "content": line}})
		if err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		if _, err := commentpolicy.Main(input, hookio.Env{}, &out, &out); err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(out.String(), "警告: "); got != (want != "") || !strings.Contains(out.String(), want) {
			t.Errorf("%q: %q を期待したが %s", line, want, out.String())
		}
	}
}

func TestAddedCommentsWithDocumentRefsOrOverOneHundredRunesAreReportedLikeTheGoLint(t *testing.T) {
	data, err := os.ReadFile("../../../tools/gorules/testdata/comment-no-refs/samples.json")
	if err != nil {
		t.Fatal(err)
	}
	var samples struct{ Refs, Plain []string }
	if err := json.Unmarshal(data, &samples); err != nil || len(samples.Refs) == 0 || len(samples.Plain) == 0 {
		t.Fatalf("見本が読めないか空: %v", err)
	}
	const ref, long = "文書の番号「", "100字を超えるコメント"
	long101, long100 := strings.Repeat("あ", 101), strings.Repeat("あ", 100)
	type sample struct {
		path, line string
		ref, long  bool
	}
	cases := make([]sample, 0, 6+len(samples.Refs)+len(samples.Plain))
	fixed := []sample{
		{path: "a.go", line: "x := 1 //nolint:gocritic // WHY: 段階1の道", ref: true},
		{path: "a.ts", line: "/** 本文は差し替えない（決定 publish-4） */", ref: true},
		{path: "a.py", line: "x = 1  # WHY: " + long101, long: true},
		{path: "a.go", line: "// WHY: " + long101, long: true},
		{path: "a.go", line: "// WHY: " + long100},
		{path: "a.go", line: "url := \"https://example.com/#1\""},
	}
	cases = append(cases, fixed...)
	for _, text := range samples.Refs {
		cases = append(cases, sample{path: "a.go", line: "// WHY: " + text, ref: true})
	}
	for _, text := range samples.Plain {
		cases = append(cases, sample{path: "a.go", line: "// WHY: " + text})
	}
	for _, c := range cases {
		input, err := json.Marshal(map[string]any{"tool_input": map[string]any{"file_path": c.path, "content": c.line}})
		if err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		if _, err := commentpolicy.Main(input, hookio.Env{}, &out, &out); err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(out.String(), ref); got != c.ref {
			t.Errorf("%s %q: 番号の知らせ %v を期待したが %v", c.path, c.line, c.ref, got)
		}
		if got := strings.Contains(out.String(), long); got != c.long {
			t.Errorf("%s %q: 100字超えの知らせ %v を期待したが %v", c.path, c.line, c.long, got)
		}
	}
}

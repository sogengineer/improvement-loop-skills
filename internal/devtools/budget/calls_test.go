//declscope:core

package budget

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// WHY: 見本を testdata に置かずこのファイルに書くと、python3 の呼び出しに数えられる
func TestPythonCallsCountsCallsButNotProseMentions(t *testing.T) {
	tb, err := ReadTable(osRepo(), "internal/devtools/budget/budget.json")
	if err != nil {
		t.Fatal(err)
	}
	var re *regexp.Regexp
	for _, it := range tb.Items {
		if it.ID == "python_calls" {
			re = regexp.MustCompile(it.Pattern)
		}
	}
	if re == nil {
		t.Fatal("表に python_calls の行が無い")
	}
	raw, err := os.ReadFile("testdata/python_calls.txt")
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		kind, line, _ := strings.Cut(row, "\t")
		if re.MatchString(line) != (kind == "call") {
			t.Errorf("%s の行の数え方が違う: %s", kind, line)
		}
	}
}

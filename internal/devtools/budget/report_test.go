//declscope:core

package budget

import (
	"bytes"
	"strings"
	"testing"
)

func TestExceededRowsAreRepeatedAtTheEndOfTheText(t *testing.T) {
	results := []Result{
		{ID: "a", Label: "上限超え", Value: 11, Limit: 10, Exceeded: true},
		{ID: "b", Label: "収まる", Value: 1, Limit: 10},
	}
	var out, errs bytes.Buffer
	if code := report(&out, &errs, results, false); code != exitOver {
		t.Fatalf("終了コード %d", code)
	}
	lines := strings.Split(strings.TrimRight(out.String(), "\n"), "\n")
	if got := lines[len(lines)-1]; got != "✗ "+line(results[0]) {
		t.Errorf("末尾の行 %q", got)
	}
	if strings.Count(out.String(), "✗ ") != 1 {
		t.Errorf("超えた行だけをもう一度出す:\n%s", out.String())
	}
	out.Reset()
	report(&out, &errs, results, true)
	if strings.Contains(out.String(), "✗") {
		t.Errorf("JSON に足した:\n%s", out.String())
	}
}

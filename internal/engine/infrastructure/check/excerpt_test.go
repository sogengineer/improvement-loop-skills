//declscope:core

package check

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestTheRuleExcerptKeepsTheViolatingLines(t *testing.T) {
	for file, wants := range map[string][]string{
		"lint":   {"trace.go:66:6: Consider preallocating", "formal.go:143:1: cyclomatic complexity 19"},
		"gotest": {"--- FAIL: TestTheRepositoryKeepsTheLayerRules", "pulls/video.go:7: domain のファイルが", "tailnet_rules_test.go:68: [error-wrap]"},
		"budget": {"✗ board_lines\t8007\t7900", "✗ file_lines\t427\t400"},
	} {
		out, err := os.ReadFile("testdata/" + file + ".log")
		if err != nil {
			t.Fatal(err)
		}
		got := ruleExcerpt(string(out))
		for _, want := range wants {
			if !strings.Contains(got, want) {
				t.Errorf("%s: %q が残らない:\n%s", file, want, got)
			}
		}
	}
}

// WHY: 共通の抜粋を広げると、設定の無いループの記録の字が変わる
func TestTheSharedExcerptDoesNotPickPlainPlaceLines(t *testing.T) {
	out := "a.go:1: x\n" + strings.Repeat("ok\n", excerptTail) + "tail\n"
	if strings.Contains(Excerpt(out), "a.go:1") {
		t.Fatal("共通の抜粋が場所の行を拾う")
	}
}

// WHY: gh のログは列と時刻と色の字（^[ か ESC）を持ち、失敗の後に片付けの行が続く
func TestExcerptKeepsTheNamesOfFailedTests(t *testing.T) {
	ci := func(lines ...string) string {
		for i, l := range lines {
			lines[i] = "check\tRun bun run check\t2026-01-02T03:04:05.1234567Z " + l
		}
		return strings.Join(lines, "\n")
	}
	noise := make([]string, 40)
	for i := range noise {
		noise[i] = fmt.Sprintf("pkg test:  ^[[32m✓^[[39m test/ok-%d.test.ts", i)
	}
	for name, c := range map[string]struct {
		out  string
		want []string
	}{
		"vitest": {out: ci(append(append([]string{"pkg test: stack = Error: 雑音", "pkg test: ^[[31m×^[[31m 期限を付ける^[[39m"}, noise...),
			"pkg test: ^[[41m FAIL ^[[49m test/a.test.ts > まとめ > 期限を付ける", "error: script \"test\" exited with code 1", "##[error]Process completed with exit code 1.", "Post job cleanup.")...),
			want: []string{"× 期限を付ける", "FAIL  test/a.test.ts > まとめ > 期限を付ける", "##[error]Process completed"}},
		"tsc": {out: strings.Join(append(append([]string{"\x1b[96msrc/a.ts\x1b[0m(3,5): \x1b[91merror\x1b[0m TS2322: 型が合わない"}, noise...), "Found 1 error.", `error: script "check" exited with code 1`), "\n"),
			want: []string{"src/a.ts(3,5): error TS2322: 型が合わない"}},
		"go test": {out: strings.Join(append(append([]string{"--- FAIL: TestSave (0.01s)", "    save_test.go:12: 読み直していない"}, noise...), "FAIL\tgithub.com/x/y\t0.2s", "FAIL"), "\n"),
			want: []string{"--- FAIL: TestSave", "save_test.go:12: 読み直していない", "FAIL\tgithub.com/x/y"}},
	} {
		got := Excerpt(c.out)
		for _, want := range c.want {
			if !strings.Contains(got, want) {
				t.Errorf("%s: %q が残らない:\n%s", name, want, got)
			}
		}
		for _, banned := range []string{"^[", "\x1b", "2026-01-02", "雑音", "Post job cleanup"} {
			if strings.Contains(got, banned) {
				t.Errorf("%s: %q が残った:\n%s", name, banned, got)
			}
		}
	}
}

func TestExcerptIsBounded(t *testing.T) {
	long := strings.Repeat("FAIL "+strings.Repeat("長", 1000)+"\n", 3)
	for i := 0; i < 100; i++ {
		long += fmt.Sprintf("--- FAIL: T%d\n", i)
	}
	lines := strings.Split(Excerpt(long), "\n")
	if len(lines) > 26 {
		t.Fatalf("%d 行", len(lines))
	}
	for _, l := range lines {
		if len([]rune(l)) > 300 {
			t.Fatalf("%d 字の行", len([]rune(l)))
		}
	}
}

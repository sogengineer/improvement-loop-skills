//declscope:core

package check

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

// WHY: 検査の道具の試験も同じ見本を読むので、片方だけ字を変えると直しの依頼文から検査が消える
const sharedSample = "../../../devtools/checkplan/testdata/failures.txt"

func bothPaths(t *testing.T, out string) []message.Text {
	t.Helper()
	printed := filepath.Join(t.TempDir(), "out")
	if err := os.WriteFile(printed, []byte(out), 0o600); err != nil {
		t.Fatal(err)
	}
	command := "cat '" + printed + "'; exit 1"
	c := NewChecks(nil, []string{script(t, command)}, nil, (&tickClock{}).Now, Commands{Check: command, PrePublish: command})
	names := []string{"GO1", CommandName, PrePublishName}
	got := make([]message.Text, 0, len(names))
	for _, name := range names {
		_, _, err := c.Run(context.Background(), t.TempDir(), name)
		if err == nil {
			t.Fatalf("%s が落ちない", name)
		}
		got = append(got, message.FromError(err))
	}
	return got
}

func TestEveryFailedCheckOfTheSharedSampleReachesThePrompt(t *testing.T) {
	sample, err := os.ReadFile(sharedSample)
	if err != nil {
		t.Fatal(err)
	}
	for _, got := range bothPaths(t, "途中の出力\n"+string(sample)) {
		for l, wants := range map[message.Language][]string{
			message.Japanese: {"GO1（終了コード 1）\n  $ (.) go run", "a.go:3:1:", "U2（終了コード 2）", "--- FAIL: TestSample", "L4（終了コード 1）", "error TS2304",
				"流していない: L5（L4 の成果が無い）", "流していない: L6（S1 の依存が入っていない）"},
			message.English: {"GO1 (exit code 1)\n  $ (.) go run", "a.go:3:1:", "U2 (exit code 2)", "L4 (exit code 1)", "error TS2304",
				"Not run: L5 (needs L4)", "Not run: L6 (needs the dependencies installed by S1)"},
		} {
			for _, want := range wants {
				if !strings.Contains(got.In(l), want) {
					t.Errorf("%q が無い:\n%s", want, got.In(l))
				}
			}
		}
		if strings.Contains(got.In(message.Japanese), "途中の出力") {
			t.Errorf("一覧の節より前が混じる:\n%s", got.In(message.Japanese))
		}
	}
}

func TestManyLongFailuresKeepEveryCheckWithinTheLimit(t *testing.T) {
	for _, checks := range []int{1, 3, 15, 40} {
		out := []string{failureSection, ""}
		for i := 0; i < checks; i++ {
			out = append(out, fmt.Sprintf("失敗: C%d（終了コード 1）", i), "  $ (.) x")
			for j := 0; j < 26; j++ {
				out = append(out, fmt.Sprintf("  c%d.go:%d: 違反", i, j))
			}
		}
		out = append(out, "流していない: L5（L4 の成果が無い）")
		for _, got := range bothPaths(t, strings.Join(out, "\n")+"\n") {
			for _, l := range []message.Language{message.Japanese, message.English} {
				text := got.In(l)
				for i := 0; i < checks; i++ {
					if !strings.Contains(text, fmt.Sprintf("  c%d.go:0: 違反", i)) {
						t.Fatalf("%d 検査: C%d の違反が無い:\n%s", checks, i, text)
					}
				}
				if n := len(strings.Split(text, "\n")); n > max(failureLinesMax, checks*(failureKeep+1)+1) {
					t.Errorf("%d 検査: %d 行", checks, n)
				}
			}
		}
	}
}

func TestViolationAfterProgressLinesStaysInThePrompt(t *testing.T) {
	for _, violation := range []string{"x.go:3: 違反", "error: 違反", "形の決まらない違反"} {
		out := []string{failureSection, ""}
		for i := 0; i < 6; i++ {
			out = append(out, fmt.Sprintf("失敗: C%d（終了コード 1）", i), "  $ (.) x")
			for j := 0; j < 8; j++ {
				out = append(out, fmt.Sprintf("  進行状況 %d", j))
			}
			out = append(out, fmt.Sprintf("  %s C%d", violation, i), "  FAIL")
		}
		for _, got := range bothPaths(t, strings.Join(out, "\n")+"\n") {
			for _, l := range []message.Language{message.Japanese, message.English} {
				text := got.In(l)
				for i := 0; i < 6; i++ {
					if !strings.Contains(text, fmt.Sprintf("  %s C%d\n", violation, i)) {
						t.Fatalf("C%d の違反が無い:\n%s", i, text)
					}
				}
			}
		}
	}
}

func TestOutputWithoutTheFailureSectionKeepsTheSharedExcerpt(t *testing.T) {
	out := "a\nFAIL x\n  " + failureSection + "\n" + strings.Repeat("ok\n", excerptTail) + "tail\n"
	for _, text := range []string{out, failureSection + "\n\n流していない: L5（L4 の成果が無い）\n"} {
		if _, ok := failureList(text); ok {
			t.Errorf("一覧の節が無いのに一覧を作った: %q", text)
		}
	}
	got := bothPaths(t, out)
	want := "check-command が落ちた（終了コード 1）: " + Excerpt(out+"\n")
	if got[1].In(message.Japanese) != want {
		t.Errorf("抜粋が変わった: %q", got[1].In(message.Japanese))
	}
}

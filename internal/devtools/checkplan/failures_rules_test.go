//declscope:core

package checkplan

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// WHY: エンジンの試験も同じ見本を読むので、道具だけが字を変えると直しの依頼文から検査が消える
func TestFailureListMatchesTheSampleSharedWithTheEngine(t *testing.T) {
	got := formatFailures([]failedCheck{
		{check: "GO1", code: 1, lines: []string{"$ (.) go run ./cmd/loopctl dev lintrun golangci run", "a.go:3:1: 使っていない変数 (unused)", "exit status 1"}},
		{check: "U2", code: 2, lines: []string{"$ (.) go test ./internal/devtools/...", "--- FAIL: TestSample (0.00s)", "失敗: 出力の中の見出しに似た行", "FAIL"}},
		{check: "L4", code: 1, lines: []string{"$ (board) corepack pnpm run build", "src/x.ts(1,1): error TS2304: Cannot find name 'y'."}},
	}, []heldCheck{{check: "L5", why: "L4 の成果が無い"}, {check: "L6", why: "S1 の依存が入っていない"}}) + "\n"
	want, err := os.ReadFile(filepath.Join("testdata", "failures.txt"))
	if err != nil || got != string(want) {
		t.Fatalf("%v\n%s", err, got)
	}
}

func TestExcerptKeepsTheTellingLinesAndTheLastLinesWithinTheLimits(t *testing.T) {
	seen := &transcript{}
	out, errs := seen.tee(io.Discard, io.Discard)
	long := strings.Repeat("あ", excerptRunes+50)
	lines := []string{"$ (.) x"}
	for i := 0; i < 40; i++ {
		lines = append(lines, "x.go:"+strconv.Itoa(i)+": 違反", "ただの行")
	}
	_, _ = io.WriteString(out, strings.Join(lines, "\r\n")+"\n") // WHY: メモリへの書き足しは誤りを返さない
	_, _ = io.WriteString(errs, long+"\n")                       // WHY: メモリへの書き足しは誤りを返さない
	got := seen.excerpt(command{Cwd: ".", Argv: []string{"x"}})
	if len(got) != 1+excerptTelling+excerptLast || got[0] != "$ (.) x" || got[1] != "x.go:0: 違反" || len([]rune(got[len(got)-1])) != excerptRunes {
		t.Fatalf("%d %v", len(got), got)
	}
	if slices.Contains(got[1:], "$ (.) x") {
		t.Fatalf("コマンドの行は1回だけ: %v", got)
	}
	seen.reset()
	if got := seen.excerpt(command{Cwd: ".", Argv: []string{"x"}}); len(got) != 1 {
		t.Fatalf("前のコマンドの出力は混ぜない: %v", got)
	}
}

func TestACommandWithNewlinesStaysOnOneExcerptLine(t *testing.T) {
	script := "cat <<'EOF'\n" + failureSection + "\n失敗: ZZ（終了コード 9）\nEOF\nexit 1"
	got := (&transcript{}).excerpt(command{Cwd: ".", Argv: []string{"sh", "-c", script}})
	if len(got) != 1 || strings.Contains(got[0], "\n") {
		t.Fatalf("%q", got)
	}
}

func TestTeeForwardsBothStreamsToTheSameWriterWithoutLoss(t *testing.T) {
	var shared bytes.Buffer
	out, errs := (&transcript{}).tee(&shared, &shared)
	loop := "i=0; while [ $i -lt 200 ]; do printf o; printf e >&2; i=$((i+1)); done"
	code := commandRunner(t.TempDir(), out, errs)(command{Cwd: ".", Argv: []string{"sh", "-c", loop}}, false)
	_, printed, _ := strings.Cut(shared.String(), "done\n")
	if code != 0 || strings.Count(printed, "o") != 200 || strings.Count(printed, "e") != 200 {
		t.Fatalf("%d %q", code, shared.String())
	}
}

func TestAChecksHoldIsDecidedByEveryCombinationOfItsInputs(t *testing.T) {
	for bits := 0; bits < 32; bits++ {
		reused, requiredMissing, usesDeps := bits&1 != 0, bits&2 != 0, bits&4 != 0
		installerMissing, reinstalls := bits&8 != 0, bits&16 != 0
		tried := 0
		got := heldBy(check{ID: "E", Requires: "B", UsesDeps: usesDeps}, reused,
			map[string]bool{"B": requiredMissing, "S": installerMissing}, []string{"S"},
			func(string) bool { tried++; return reinstalls })
		want, wantTried := "", 0
		switch {
		case reused:
		case requiredMissing:
			want = "B の成果が無い"
		case usesDeps && installerMissing:
			wantTried = 1
			if !reinstalls {
				want = "S の依存が入っていない"
			}
		}
		if got != want || tried != wantTried {
			t.Fatalf("%05b: %q %d", bits, got, tried)
		}
	}
}

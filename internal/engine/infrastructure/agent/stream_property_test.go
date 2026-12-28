//declscope:core

package agent

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
)

const limitText = "Claude usage limit reached"

func noiseLine(rt *rapid.T) string {
	switch rapid.IntRange(0, 3).Draw(rt, "noise") {
	case 0:
		return fmt.Sprintf(`{"type":"assistant","message":{"content":"%s"},"usage":{"input_tokens":%d,"output_tokens":%d}}`,
			limitText, rapid.IntRange(1, 999).Draw(rt, "a"), rapid.IntRange(1, 999).Draw(rt, "b"))
	case 1:
		return `{"type":"user","message":{"content":"` + limitText + `"}}`
	case 2:
		return `{"type":"system","subtype":"init"}`
	}
	return "working..."
}

func noise(rt *rapid.T, max int) []string {
	n := rapid.IntRange(0, max).Draw(rt, "n")
	out := make([]string, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, noiseLine(rt))
	}
	return out
}

func TestUsageAndTheEndComeOnlyFromTheResultLineHoweverProgressLinesAreMixed(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		input, output := rapid.IntRange(1, 9999).Draw(rt, "input"), rapid.IntRange(1, 9999).Draw(rt, "output")
		cache := rapid.IntRange(0, 999).Draw(rt, "cache")
		result := fmt.Sprintf(`{"type":"result","result":"こたえ","is_error":false,"usage":{"input_tokens":%d,"output_tokens":%d,"cache_read_input_tokens":%d}}`, input, output, cache)
		lines := append(append(noise(rt, 4), result), noise(rt, 3)...)
		reply, usage, err := readEnd(strings.Join(lines, "\n"), "", nil)
		if err != nil || reply != "こたえ" || usage.Input() != int64(input) || usage.Output() != int64(output) || usage.Cache() != int64(cache) {
			rt.Fatalf("結果の行だけから読まない: %q %+v %v", reply, usage, err)
		}
		limited := fmt.Sprintf(`{"type":"result","result":"%s. resets 2026-12-20T05:00:00Z","is_error":true,"usage":{"input_tokens":%d}}`, limitText, input)
		_, usage, err = readEnd(strings.Join(append(noise(rt, 4), limited), "\n"), "", errors.New("exit 1"))
		var limit *wrap.UsageLimitError
		if !errors.As(err, &limit) || usage.Input() != int64(input) {
			rt.Fatalf("結果の行の上限を上限と読まない: %v %+v", err, usage)
		}
	})
}

func TestAnEndWithoutAResultLineIsAUsageLimitOnlyWhenTheProgressTextSaysSoNotTheReadCode(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		said := rapid.Bool().Draw(rt, "said")
		lines := noise(rt, 5)
		if said {
			lines = append(lines, limitText)
		}
		_, usage, err := readEnd(strings.Join(lines, "\n"), "", errors.New("exit 1"))
		var limit *wrap.UsageLimitError
		if errors.As(err, &limit) != said || usage.Missing() == "" {
			rt.Fatalf("結果の行が無い終わりの読み（上限と言う字 %v）: %v %+v", said, err, usage)
		}
	})
}

func TestTheModelIsNeverStackedOnALaunchThatNamesOneAndIsAddedOtherwise(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		named := rapid.SampledFrom([]string{"", "--model x", "--model=x"}).Draw(rt, "named")
		base := []string{"claude", "-p"}
		if named != "" {
			base = append(base, strings.Fields(named)...)
		}
		got := strings.Join(withModel(base, "fable"), " ")
		want := strings.Join(base, " ")
		if named == "" {
			want += " --model fable"
		}
		if got != want || strings.Count(got, "--model") != 1 {
			rt.Fatalf("--model がちょうど1つでない: %q（起動の文 %q）", got, strings.Join(base, " "))
		}
	})
}

func TestARealLaunchPutsTheModelOnTheCommandLineAndKeepsTheEndReading(t *testing.T) {
	a := NewAgent(fake(t, `cat >/dev/null
echo '{"type":"assistant","message":{"content":"Claude usage limit reached"}}'
echo '{"type":"result","result":"ok","is_error":false,"usage":{"input_tokens":3}}'`), os.Environ())
	reply, usage, err := a.Run(context.Background(), "fable", "", t.TempDir(), "x")
	if err != nil || reply != "ok" || usage.Input() != 3 {
		t.Fatalf("%q %+v %v", reply, usage, err)
	}
}

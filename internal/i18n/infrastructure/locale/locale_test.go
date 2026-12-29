//declscope:core

package locale

import (
	"runtime"
	"slices"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

func TestAnExplicitLocaleDecidesOnEveryMachine(t *testing.T) {
	t.Setenv("LANG", "ja_JP.UTF-8")
	for all, want := range map[string]message.Language{"ja_JP.UTF-8": message.Japanese, "en_US.UTF-8": message.English, "C": message.English} {
		t.Setenv("LC_ALL", all)
		if got := Detect(); got != want {
			t.Errorf("LC_ALL=%s: %s", all, got)
		}
	}
}

func TestTheFirstLanguageWeSpeakWins(t *testing.T) {
	for _, c := range []struct {
		tags []string
		want message.Language
	}{
		{[]string{"ja-JP", "en-JP"}, message.Japanese},
		{[]string{"en-JP", "ja-JP"}, message.English},
		{[]string{"fr-FR", "ja-FR", "en-FR"}, message.Japanese},
		{[]string{"fr-FR"}, message.English},
		{nil, message.English},
	} {
		if got := first(c.tags...); got != c.want {
			t.Errorf("%v: %s", c.tags, got)
		}
	}
}

func TestTheAnswerOfTheMacIsReadInOrder(t *testing.T) {
	if got := listed("(\n    \"ja-JP\",\n    \"en-JP\",\n    fr\n)\n"); !slices.Equal(got, []string{"ja-JP", "en-JP", "fr"}) {
		t.Fatalf("%q", got)
	}
}

func TestTheTerminalLocaleDecidesOnlyWhereTheMachineHasNoAnswer(t *testing.T) {
	t.Setenv("LC_ALL", "")
	want := message.Japanese
	if tags := preferred(); len(tags) > 0 {
		want = first(tags...)
	} else if runtime.GOOS == "darwin" {
		t.Log("この Mac は言語の並びを答えない")
	}
	for _, c := range [][2]string{{"ja_JP.UTF-8", "en_US.UTF-8"}, {"", "ja_JP.UTF-8"}} {
		t.Setenv("LC_MESSAGES", c[0])
		t.Setenv("LANG", c[1])
		if got := Detect(); got != want {
			t.Errorf("LC_MESSAGES=%s LANG=%s: %s（期待 %s）", c[0], c[1], got, want)
		}
	}
}

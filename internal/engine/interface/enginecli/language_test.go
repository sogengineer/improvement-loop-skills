//declscope:core

package enginecli

import (
	"bytes"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/settings"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/recordfile"
)

var japaneseLetters = regexp.MustCompile(`[\p{Hiragana}\p{Katakana}\p{Han}、。「」（）・]`)

func steerEnglish(args []string, o, e *bytes.Buffer) int { return Steer(args, o, e) }

func writeLanguage(t *testing.T, config, language string) {
	t.Helper()
	raw, err := os.ReadFile(config)
	if err != nil {
		t.Fatal(err)
	}
	body, _, _ := strings.Cut(string(raw), "language:")
	if err := os.WriteFile(config, []byte(body+"language: "+language+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestTheEngineCommandsSpeakTheLanguageTheLoopStartedWith(t *testing.T) {
	// WHY: 機械の言語を日本語に固定しないと、写しの言語でなく機械の言語で出ても通る
	t.Setenv("LC_ALL", "ja_JP.UTF-8")
	config, loop := writeConfig(t)
	writeLanguage(t, config, "en")
	english := func(command func([]string, *bytes.Buffer, *bytes.Buffer) int, want string, args ...string) {
		t.Helper()
		_, out, errOut := call(t, command, append([]string{"--config", config}, args...)...)
		if got := out + errOut; !strings.Contains(got, want) || japaneseLetters.MatchString(got) {
			t.Errorf("%q の英語の文でない: %s", want, got)
		}
	}
	english(status, "The loop has not started yet")
	english(start, "Started the loop")
	writeLanguage(t, config, "ja")
	english(start, "already started")
	store := recordfile.NewRecordFile(settings.Record(loop), func() domain.Instant { return 5 }, nil)
	stamp := domain.NewStamp(11, 1, "r1/a", 0)
	if _, err := store.Append(domain.NewEscalatedEntry(stamp, domain.LimitReached, domain.NoReply, 0).WithNote("attempt limit")); err != nil {
		t.Fatal(err)
	}
	english(status, "Your turn: 2")
	english(status, "Escalation limit_reached: attempt limit", "--json")
	english(metrics, "## Figures for round 1")
	english(answer, "is not awaiting an answer", "--lane", "r1", "--question", "db", "--choice", "go")
	english(steerEnglish, "there is no such theme", "--lane", "r1/none", "--text", "x")
}

func TestAnUnreadableRecordDoesNotLetALeftoverCopyChooseTheLanguage(t *testing.T) {
	t.Setenv("LC_ALL", "ja_JP.UTF-8")
	config, loop := writeConfig(t)
	writeLanguage(t, config, "ja")
	raw, err := os.ReadFile(config)
	if err != nil {
		t.Fatal(err)
	}
	// WHY: 開始の追記に失敗した形にする。写しだけがあり、記録のロックは開けない
	if err := os.MkdirAll(settings.Record(loop)+".lock", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(settings.Pinned(loop), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	writeLanguage(t, config, "en")
	code, _, errOut := call(t, status, "--config", config)
	if code == exitOK || japaneseLetters.MatchString(errOut) {
		t.Errorf("始めていないループの誤りが元の設定の言語でない（%d）: %s", code, errOut)
	}
}

func TestErrorsBeforeTheConfigIsReadSpeakTheLanguageOfTheMachine(t *testing.T) {
	config, _ := writeConfig(t)
	for locale, japanese := range map[string]bool{"en_US.UTF-8": false, "ja_JP.UTF-8": true} {
		t.Setenv("LC_ALL", locale)
		for _, c := range []struct {
			command func([]string, *bytes.Buffer, *bytes.Buffer) int
			needed  []string
		}{
			{start, nil}, {status, nil}, {metrics, nil},
			{answer, []string{"--lane", "r1", "--question", "q", "--choice", "c"}},
			{steerEnglish, []string{"--lane", "r1/a", "--text", "x"}},
		} {
			missing := append([]string{"--config", config + ".none"}, c.needed...)
			for _, args := range [][]string{nil, {"-h"}, missing} {
				code, _, errOut := call(t, c.command, args...)
				if code == exitOK || japaneseLetters.MatchString(errOut) != japanese {
					t.Errorf("%s %v: 機械の言語の誤りでない（%d）: %s", locale, args, code, errOut)
				}
			}
		}
	}
}

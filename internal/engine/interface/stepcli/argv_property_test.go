//declscope:core

package stepcli

import (
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/engine"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/settings"
)

func count(argv []string, flag string) int {
	n := 0
	for _, w := range argv {
		if w == flag || strings.HasPrefix(w, flag+"=") {
			n++
		}
	}
	return n
}

func TestAClaudeLaunchAlwaysEndsWithStreamJsonAndOneVerboseWhateverTheCommandAlreadyWrites(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		command := rapid.SampledFrom([]string{"claude -p", "/opt/bin/claude -p", "env FOO=1 claude -p", "claude-headless -p"}).Draw(rt, "command")
		for _, extra := range []struct {
			flag string
			on   bool
		}{{"--output-format stream-json", rapid.Bool().Draw(rt, "format")}, {"--verbose", rapid.Bool().Draw(rt, "verbose")}} {
			if extra.on {
				command += " " + extra.flag
			}
		}
		seat := rapid.SampledFrom([]string{engine.SeatMain, engine.SeatFallback, engine.SeatIndependent}).Draw(rt, "seat")
		argv := agentArgv(settings.Settings{Agent: command, Review: command}, seat)
		format, ok := settings.OutputFormat(strings.Join(argv, " "))
		if !ok || format != settings.StreamFormat || count(argv, "--verbose") != 1 || count(argv, "--output-format") != 1 {
			rt.Fatalf("起こす引数 %q（起動の文 %q）の出力の形 %q・--verbose が決まりに合わない", argv, command, format)
		}
	})
}

func TestALaunchThatIsNotClaudeKeepsItsWordsUnchanged(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		command := rapid.SampledFrom([]string{"codex exec --sandbox read-only", "env X=1 codex exec", "/usr/local/bin/other -p --output-format json", "nice -n 5 codex exec"}).Draw(rt, "command")
		seat := rapid.SampledFrom([]string{engine.SeatMain, engine.SeatFallback, engine.SeatIndependent}).Draw(rt, "seat")
		got := agentArgv(settings.Settings{Agent: command, Review: command}, seat)
		if strings.Join(got, " ") != strings.Join(strings.Fields(command), " ") {
			rt.Fatalf("claude でない起動の語が変わった: %q（起動の文 %q）", got, command)
		}
	})
}

func TestTheSeatPicksWhichCommandIsLaunched(t *testing.T) {
	s := settings.Settings{Agent: "claude -p", Review: "codex exec"}
	for seat, want := range map[string]string{engine.SeatIndependent: "codex", engine.SeatMain: "claude", engine.SeatFallback: "claude"} {
		if got := agentArgv(s, seat)[0]; got != want {
			t.Errorf("席 %s は %s を起こす。%s", seat, want, got)
		}
	}
}

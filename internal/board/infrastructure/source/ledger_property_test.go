//declscope:core

package source

import (
	"context"
	"io"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/settings"
)

func ledgerCommands() []string {
	flags := []string{" -p", " --verbose", " --model own", " --model=own", " --add-dir /", " --allowedTools Bash,Write", " --dangerously-skip-permissions",
		" --permission-mode bypassPermissions", " --tools Bash", " --tools=Bash", " --mcp-config x.json", " --mcp-config=x.json"}
	out := make([]string, 0, 1+len(flags)*(1+len(flags)))
	out = append(out, "")
	for _, first := range flags {
		out = append(out, first)
		for _, second := range flags {
			out = append(out, first+second)
		}
	}
	return out
}

func ledgerValues(args []string, flag string) []string {
	var out []string
	for i, arg := range args {
		value, given := strings.CutPrefix(arg, flag+"=")
		if arg == flag && i+1 < len(args) {
			value, given = args[i+1], true
		}
		if given {
			out = append(out, value)
		}
	}
	return out
}

func TestLedgerPTalk01(t *testing.T) {
	t.Log("P-TALK-01")
	t.Setenv("LOOP_STEP_AGENT", "")
	reads := []string{"Read", "Grep", "Glob", "StructuredOutput"}
	reply := talkPrinting(`{"type":"result","structured_output":` + talkSaid + `}`)
	for _, words := range ledgerCommands() {
		f := newTalkFake(t, words, "", reply)
		pinned, err := f.source.pinned()
		if err != nil {
			t.Fatal(err)
		}
		adds := strings.Contains(words, "--tools") || strings.Contains(words, "--mcp-config")
		if opensTalk(pinned) == adds {
			t.Fatalf("%q: 道具を足す起動の文か %v なのに、会話を開けるかも同じ", words, adds)
		}
		if adds {
			continue
		}
		if _, err := f.source.Talk(context.Background(), []byte(`{}`)); err != nil {
			t.Fatalf("%q: %v", words, err)
		}
		args := strings.Split(strings.TrimSuffix(f.kept(t, "args"), "\x00"), "\x00")
		tools := strings.Split(strings.Join(ledgerValues(args, "--tools"), ","), ",")
		if slices.ContainsFunc(tools, func(tool string) bool { return !slices.Contains(reads, tool) }) {
			t.Fatalf("%q: 読む道具でない物を渡した %q", words, tools)
		}
		if !slices.Contains(args, "--strict-mcp-config") || !slices.Equal(ledgerValues(args, "--mcp-config"), []string{`{"mcpServers":{}}`}) {
			t.Fatalf("%q: 外の道具を渡した %q", words, args)
		}
		if got := f.kept(t, "env"); got != "1" {
			t.Fatalf("%q: エージェントの見分けが無い %q", words, got)
		}
	}
}

func TestLedgerPTalk04(t *testing.T) {
	t.Log("P-TALK-04")
	isolate(t, "exit 1")
	config := put(t, t.TempDir(), "a", "")
	given, err := settings.Read(config)
	if err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(config)
	if err != nil {
		t.Fatal(err)
	}
	starts := func(path, command string) {
		write(t, path, string(body)+"harness:\n  runner:\n    command: "+command+"\n")
	}
	finder := &Finder{Configs: []string{config}, Log: io.Discard}
	for _, now := range []string{"claude -p", "codex exec"} {
		starts(config, now)
		for _, words := range ledgerCommands() {
			adds := strings.Contains(words, "--tools") || strings.Contains(words, "--mcp-config")
			for program, takes := range map[string]bool{"claude": true, "codex": false} {
				starts(settings.Pinned(given.Loop), program+words)
				if got := finder.List()[0].Loop.Talks; got != (takes && !adds) {
					t.Fatalf("%q で始め、いまの設定が %q のループ: 会話の欄 %v", program+words, now, got)
				}
			}
		}
	}
}

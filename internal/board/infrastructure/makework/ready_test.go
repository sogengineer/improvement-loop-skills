//go:build unix

//declscope:core

package makework

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/board/domain/videomake"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/settings"
)

var checkedItems = []string{"node", "ffmpeg", "ffprobe", "pnpm", "browser", "engine"}

type readyBench struct {
	studio                *Studio
	dir, bin, log, claude string
	target                videomake.Target
	spawned               *[][]string
}

func preflightReply(missing string) string {
	items := make([]string, 0, len(checkedItems))
	for _, name := range checkedItems {
		ok := "true"
		if name == missing {
			ok = "false"
		}
		items = append(items, `{"name":"`+name+`","ok":`+ok+`}`)
	}
	return `{"items":[` + strings.Join(items, ",") + `]}`
}

func loopAt(t *testing.T, dir, command string) videomake.Target {
	t.Helper()
	config := filepath.Join(dir, "config.yaml")
	body := "reports-dir: " + dir + "\nproject-dir: " + dir + "\nharness:\n  runner:\n    command: " + command + "\n"
	write(t, config, body)
	given, err := settings.Read(config)
	if err != nil {
		t.Fatal(err)
	}
	write(t, settings.Pinned(given.Loop), body)
	return videomake.NewTarget(config, "o/r", 1)
}

func newReadyBench(t *testing.T) readyBench {
	t.Helper()
	_, _ = newTestStore(t) // WHY: 状態の場所を試験のフォルダにする
	dir := t.TempDir()
	b := readyBench{dir: dir, bin: filepath.Join(dir, "bin"), log: filepath.Join(dir, "calls"), claude: filepath.Join(dir, "claude"), spawned: &[][]string{}}
	for name, value := range map[string]string{"HOME": dir, "XDG_CONFIG_HOME": filepath.Join(dir, "config"), "XDG_CACHE_HOME": filepath.Join(dir, "cache"),
		"CLAUDE_CONFIG_DIR": b.claude, "TTS_URL": "http://127.0.0.1:1", "PATH": b.bin + ":/bin:/usr/bin",
		"GH_TOKEN": "", "GITHUB_TOKEN": "", "GH_ENTERPRISE_TOKEN": "", "GITHUB_ENTERPRISE_TOKEN": ""} {
		t.Setenv(name, value)
	}
	executable(t, filepath.Join(b.bin, "node"), `#!/bin/sh
echo "node $*" >> "`+b.log+`"
case "$1" in
*/preflight.ts) cat "`+dir+`/preflight.json" ;;
*/order.ts) cat "`+dir+`/order.json" ;;
esac
`)
	for _, name := range []string{"pnpm", "npm", "corepack", "brew", "claude"} {
		executable(t, filepath.Join(b.bin, name), "#!/bin/sh\necho \""+name+" $*\" >> \""+b.log+"\"\n")
	}
	write(t, filepath.Join(dir, "config", "improvement-loop", "board.json"), `{"filmClaudeToken":"film-token"}`)
	write(t, filepath.Join(dir, "preflight.json"), preflightReply(""))
	write(t, filepath.Join(dir, "order.json"), `{"errors":[]}`)
	write(t, filepath.Join(dir, "plugin", ".claude-plugin", "plugin.json"), `{"version":"0.6.0"}`)
	write(t, filepath.Join(b.claude, "plugins", "installed_plugins.json"), `{"plugins":{"`+pluginName+`":[{"installPath":"`+dir+`/plugin"}]}}`)
	b.target = loopAt(t, dir, "claude -p")
	var err error
	if b.studio, err = NewStudio("unused"); err != nil {
		t.Fatal(err)
	}
	b.studio.sandbox = "/bin/sh"
	b.studio.spawn = func(args []string, _, _ string, _ *os.File) error {
		*b.spawned = append(*b.spawned, args)
		return nil
	}
	return b
}

func (b readyBench) ask(t *testing.T) Answer {
	t.Helper()
	answer, err := b.studio.Ask(context.Background(), b.target, testOrder(t, fullOrder))
	if err != nil {
		t.Fatal(err)
	}
	return answer
}

func (b readyBench) refused(t *testing.T, name string) {
	t.Helper()
	answer := b.ask(t)
	if !slices.ContainsFunc(answer.Needs, func(n Need) bool { return n.Name == name && n.Fix.In("ja") != "" }) {
		t.Fatalf("%s が足りない物に出ない: %+v", name, answer)
	}
	state, err := b.studio.Flow.Store.Load()
	if err != nil {
		t.Fatal(err)
	}
	last, kept := state.Last()
	if _, started := state.Next(); started || len(*b.spawned) > 0 {
		t.Fatal("足りないのに始めた")
	}
	if !kept || last.Order().Raw() == nil || last.Target() != b.target {
		t.Fatal("注文が残っていない")
	}
	calls, _ := os.ReadFile(b.log) // WHY: 何も呼んでいなければ無い
	if strings.Contains(string(calls), "install") || strings.Contains(string(calls), "enable") {
		t.Fatal("導入を呼んだ: " + string(calls))
	}
}

func TestEveryMissingThingStopsTheAskWithoutInstallingAnything(t *testing.T) {
	for _, name := range checkedItems {
		t.Run(name, func(t *testing.T) {
			b := newReadyBench(t)
			write(t, filepath.Join(b.dir, "preflight.json"), preflightReply(name))
			b.refused(t, name)
		})
	}
	broken := map[string]func(*testing.T, *readyBench){
		"wakarium": func(t *testing.T, b *readyBench) {
			write(t, filepath.Join(b.dir, "plugin", ".claude-plugin", "plugin.json"), `{"version":"0.5.2"}`)
		},
		"sandbox": func(_ *testing.T, b *readyBench) { b.studio.sandbox = filepath.Join(b.dir, "none") },
		"claude":  func(t *testing.T, b *readyBench) { b.target = loopAt(t, b.dir, "codex exec") },
		"token": func(t *testing.T, b *readyBench) {
			write(t, filepath.Join(b.dir, "config", "improvement-loop", "board.json"), `{}`)
		},
		"github-token": func(t *testing.T, _ *readyBench) { t.Setenv("GH_TOKEN", "secret") },
		"disk": func(t *testing.T, b *readyBench) {
			executable(t, filepath.Join(b.bin, "df"), "#!/bin/sh\necho head\necho 'd 9 8 100 1% /'\n")
		},
		"node": func(t *testing.T, b *readyBench) {
			if err := os.Remove(filepath.Join(b.bin, "node")); err != nil {
				t.Fatal(err)
			}
		},
	}
	for name, breakIt := range broken {
		t.Run(name, func(t *testing.T) {
			b := newReadyBench(t)
			breakIt(t, &b)
			b.refused(t, name)
		})
	}
}

func TestAMiswrittenVoiceEngineSettingIsAMissingThingAndKeepsTheOrder(t *testing.T) {
	b := newReadyBench(t)
	write(t, filepath.Join(b.dir, "config", "improvement-loop", "board.json"), `{"filmClaudeToken":"film-token","voiceEngine":"/path/run"}`)
	write(t, filepath.Join(b.dir, "preflight.json"), preflightReply("engine"))
	b.refused(t, "engine")
}

func TestAGitHubCredentialVariableAlsoStopsTheContinue(t *testing.T) {
	b := newReadyBench(t)
	t.Setenv("GITHUB_TOKEN", "secret")
	answer, err := b.studio.Continue("any")
	if err != nil || len(answer.Needs) != 1 || answer.Needs[0].Name != "github-token" || len(*b.spawned) > 0 {
		t.Fatal(answer, err)
	}
}

func TestAReadyMacStartsTheWorkAndAFaultInTheOrderDoesNot(t *testing.T) {
	b := newReadyBench(t)
	write(t, filepath.Join(b.dir, "order.json"), `{"errors":[{"field":"title","message":"長い"}]}`)
	if answer := b.ask(t); len(answer.Faults) != 1 || answer.Faults[0].Field != "title" || len(*b.spawned) > 0 {
		t.Fatalf("注文の誤りで始めた: %+v", answer)
	}
	write(t, filepath.Join(b.dir, "order.json"), `{"errors":[]}`)
	answer := b.ask(t)
	if len(answer.Needs)+len(answer.Faults) > 0 || answer.Refused != videomake.Accepted || len(*b.spawned) != 1 || (*b.spawned)[0][1] != "work" {
		t.Fatalf("始まらない: %+v %v", answer, *b.spawned)
	}
}

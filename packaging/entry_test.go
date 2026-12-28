//declscope:core

package packaging

import (
	"os"
	"path/filepath"
	"testing"
)

const echoArguments = "#!/bin/sh\nprintf '[%s]' \"$@\"\necho\ncat\nexit 7\n"

func newEntry(t *testing.T) (*machine, string, string) {
	t.Helper()
	m := newMachine(t)
	modules := filepath.Join(m.dir, "prefix", "lib", "node_modules")
	entry := filepath.Join(modules, "improvement-loop", "bin", "loopctl")
	body, err := os.ReadFile(filepath.Join("npm", "loopctl"))
	if err != nil {
		t.Fatal(err)
	}
	script(t, entry, string(body))
	command := filepath.Join(m.dir, "prefix", "bin", "loopctl")
	link(t, filepath.Join("..", "lib", "node_modules", "improvement-loop", "bin", "loopctl"), command)
	return m, modules, command
}

func TestTheEntryStartsTheInstalledBinaryWithTheSameArgumentsInputAndExitCode(t *testing.T) {
	t.Parallel()
	layouts := map[string]string{
		"入れ子": filepath.Join("improvement-loop", "node_modules", "improvement-loop-darwin-arm64"),
		"平ら":  "improvement-loop-linux-x64",
	}
	for name, installedAt := range layouts {
		name, installedAt := name, installedAt
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			m, modules, command := newEntry(t)
			script(t, filepath.Join(modules, installedAt, "bin", "loopctl"), echoArguments)
			want := result{out: "[request][空白の ある 文][*]\n標準入力の行\n", code: 7}
			if got := m.run(t, m.dir, command, "request", "空白の ある 文", "*"); got != want {
				t.Errorf("引数・標準入力・終了コードがそのまま渡らない: %+v", got)
			}
		})
	}
}

func TestTheEntryTellsHowToReinstallWhenNoBinaryCanRun(t *testing.T) {
	t.Parallel()
	m, modules, command := newEntry(t)
	write(t, filepath.Join(modules, "improvement-loop-linux-x64", "bin", "loopctl"), echoArguments, 0o644)
	m.fake(t, "uname", `[ "$*" = -sm ] && echo 'Linux ppc64le'`)
	want := result{code: 1, errOut: "loopctl: この機械（Linux ppc64le）で動く実行ファイルが入っていない。" +
		"配っているのは Mac と Linux の arm64・x64。その機械なら、npm install -g improvement-loop@latest を流し直す\n"}
	if got := m.run(t, m.dir, command, "runner"); got != want {
		t.Errorf("1 と案内を期待する: %+v", got)
	}
}

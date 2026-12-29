//declscope:core

package packaging

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type entry struct {
	*machine
	modules, command string
}

func newEntry(t *testing.T, uname string) entry {
	t.Helper()
	m := newMachine(t)
	m.fake(t, "uname", `[ "$*" = -sm ] && echo '`+uname+`'`)
	modules := filepath.Join(m.dir, "prefix", "lib", "node_modules")
	body, err := os.ReadFile(filepath.Join("npm", "loopctl"))
	if err != nil {
		t.Fatal(err)
	}
	script(t, filepath.Join(modules, "improvement-loop", "bin", "loopctl"), string(body))
	command := filepath.Join(m.dir, "prefix", "bin", "loopctl")
	link(t, filepath.Join("..", "lib", "node_modules", "improvement-loop", "bin", "loopctl"), command)
	return entry{m, modules, command}
}

func (e entry) install(t *testing.T, targets []string, under ...string) {
	t.Helper()
	dir := filepath.Join(append([]string{e.modules}, under...)...)
	for _, target := range targets {
		script(t, filepath.Join(dir, "improvement-loop-"+target, "bin", "loopctl"),
			"#!/bin/sh\necho "+target+"\nprintf '[%s]' \"$@\"\necho\ncat\nexit 7\n")
	}
}

func TestTheEntryStartsTheBinaryForThisMachineWithTheSameArgumentsInputAndExitCode(t *testing.T) {
	t.Parallel()
	everyTarget := []string{"darwin-arm64", "darwin-x64", "linux-arm64", "linux-x64"}
	nested := []string{"improvement-loop", "node_modules"}
	cases := map[string]struct {
		uname     string
		installed []string
		under     []string
		want      string
	}{
		"本体の中に入っている":                {"Darwin arm64", []string{"darwin-arm64"}, nested, "darwin-arm64"},
		"本体の隣に入っている":                {"Linux x86_64", []string{"linux-x64"}, nil, "linux-x64"},
		"全部の機械用が並ぶ Apple シリコンの Mac": {"Darwin arm64", everyTarget, nil, "darwin-arm64"},
		"全部の機械用が並ぶ Intel の Mac":     {"Darwin x86_64", everyTarget, nil, "darwin-x64"},
		"全部の機械用が並ぶ arm64 の Linux":   {"Linux aarch64", everyTarget, nested, "linux-arm64"},
		"全部の機械用が並ぶ x64 の Linux":     {"Linux x86_64", everyTarget, nested, "linux-x64"},
		"Rosetta の端末":               {"Darwin x86_64", []string{"darwin-arm64"}, nested, "darwin-arm64"},
		"Intel 用の Node で入れた":        {"Darwin arm64", []string{"darwin-x64"}, nested, "darwin-x64"},
	}
	for name, c := range cases {
		name, c := name, c
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newEntry(t, c.uname)
			e.install(t, c.installed, c.under...)
			want := result{out: c.want + "\n[request][空白の ある 文][*]\n標準入力の行\n", code: 7}
			if got := e.run(t, e.dir, e.command, "request", "空白の ある 文", "*"); got != want {
				t.Errorf("%s 用が起きないか、引数・標準入力・終了コードがそのまま渡らない: %+v", c.want, got)
			}
		})
	}
}

func TestTheEntryPrefersTheBinaryOfThisMachineToANearerOne(t *testing.T) {
	t.Parallel()
	e := newEntry(t, "Darwin arm64")
	e.install(t, []string{"darwin-x64"}, "improvement-loop", "node_modules")
	e.install(t, []string{"darwin-arm64"})
	if got := e.run(t, e.dir, e.command); !strings.HasPrefix(got.out, "darwin-arm64\n") {
		t.Errorf("近くにある Intel 用を先に起こした: %+v", got)
	}
}

func TestTheEntryTellsHowToReinstallWhenNoBinaryCanRun(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		uname   string
		arrange func(*testing.T, entry)
	}{
		"配っていない機械": {"Linux ppc64le", func(t *testing.T, e entry) { e.install(t, []string{"linux-x64"}) }},
		"別の機械用だけがある": {"Linux x86_64", func(t *testing.T, e entry) {
			e.install(t, []string{"darwin-arm64", "darwin-x64", "linux-arm64"})
		}},
		"上のフォルダに別の版がある": {"Linux x86_64", func(t *testing.T, e entry) {
			e.install(t, []string{"linux-x64"}, "..", "..", "node_modules")
		}},
		"実行できない": {"Linux x86_64", func(t *testing.T, e entry) {
			write(t, filepath.Join(e.modules, "improvement-loop-linux-x64", "bin", "loopctl"), "", 0o644)
		}},
	}
	for name, c := range cases {
		name, c := name, c
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newEntry(t, c.uname)
			c.arrange(t, e)
			want := result{code: 1, errOut: "loopctl: no executable for this machine (" + c.uname + ") is installed. " +
				"Builds are provided for Mac and Linux on arm64 and x64. If this is one of them, run npm install -g improvement-loop@latest again.\n" +
				"loopctl: この機械（" + c.uname + "）で動く実行ファイルが入っていない。" +
				"配っているのは Mac と Linux の arm64・x64。その機械なら、npm install -g improvement-loop@latest を流し直す\n"}
			if got := e.run(t, e.dir, e.command, "runner"); got != want {
				t.Errorf("1 と案内を期待する: %+v", got)
			}
		})
	}
}

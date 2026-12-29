//declscope:core

package packaging

import (
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const appName = "Loop Board.app"

type installed struct {
	*machine
	pkg, command, loopctl, app string
}

// WHY: 引数と標準入力を見ないと、仕上げが無いフックの名で確かめるようになっても試験が通る
func fakeLoopctl(mark string, code string) string {
	return "#!/bin/sh\n# " + mark + "\n[ \"$*\" = \"hook pr-permission\" ] && [ \"$(cat)\" = '{}' ] || exit 9\nexit " + code + "\n"
}

func newInstalled(t *testing.T) installed {
	t.Helper()
	m := newMachine(t)
	m.fakeClaude(t)
	m.fakePgrep(t)
	pkg := filepath.Join(m.dir, "lib", "node_modules", "improvement-loop", "node_modules", "improvement-loop-darwin-arm64")
	body, err := os.ReadFile("loopctl-setup")
	if err != nil {
		t.Fatal(err)
	}
	script(t, filepath.Join(pkg, "bin", "loopctl-setup"), string(body))
	script(t, filepath.Join(pkg, "bin", "loopctl"), fakeLoopctl("新しい版", "0"))
	write(t, filepath.Join(pkg, "libexec", "version"), skillsVersion+"\n", 0o644)
	write(t, filepath.Join(pkg, "libexec", "guards-version"), guardsVersion+"\n", 0o644)
	write(t, filepath.Join(pkg, appName, "Contents", "mark"), "新しい版", 0o644)
	return installed{machine: m, pkg: pkg, command: filepath.Join(pkg, "bin", "loopctl-setup"),
		loopctl: filepath.Join(m.binHome, guardsVersion, "loopctl"), app: filepath.Join(m.home, "Applications", appName)}
}

func (s installed) putPrevious(t *testing.T) {
	t.Helper()
	script(t, s.loopctl, fakeLoopctl("前の版", "0"))
	write(t, filepath.Join(s.app, "Contents", "mark"), "前の版", 0o644)
}

func (s installed) setup(t *testing.T) result {
	t.Helper()
	return s.run(t, s.dir, s.command)
}

func (s installed) expectPair(t *testing.T, mark string) {
	t.Helper()
	if got := read(t, s.loopctl); !strings.Contains(got, mark) {
		t.Errorf("loopctl が %sでない: %q", mark, got)
	}
	if got := read(t, filepath.Join(s.app, "Contents", "mark")); got != mark {
		t.Errorf("アプリが %sでない: %q", mark, got)
	}
	for path := range s.files(t) {
		if strings.Contains(path, ".loop-board.") || strings.Contains(path, "loopctl.") {
			t.Errorf("一時の物が残った: %s", path)
		}
	}
}

func (s installed) files(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, root := range []string{s.binHome, filepath.Join(s.home, "Applications"), s.tmp} {
		err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			info, err := entry.Info()
			if err != nil {
				return err
			}
			content := info.Mode().String()
			if info.Mode().IsRegular() {
				content += " " + read(t, path)
			}
			out[strings.TrimPrefix(path, s.dir)] = content
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return out
}

var claudeCalls = []string{
	"claude plugin marketplace add sogengineer/improvement-loop-skills",
	"claude plugin marketplace update improvement-loop-skills",
	"claude plugin install improvement-loop-skills@improvement-loop-skills",
	"claude plugin update improvement-loop-skills@improvement-loop-skills",
}

func TestSetupInstallsEverythingAndRepeatsWithTheSameResult(t *testing.T) {
	t.Parallel()
	s := newInstalled(t)
	first := s.setup(t)
	if first.code != 0 {
		t.Fatalf("初めての仕上げが落ちた: %+v", first)
	}
	if got := s.logged(); !slices.Equal(got, claudeCalls) {
		t.Errorf("claude の呼び方が違う: %q", got)
	}
	if info, err := os.Lstat(s.loopctl); err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o111 == 0 {
		t.Errorf("loopctl が実行できる普通のファイルとして置かれていない: %v %v", info, err)
	}
	if got := read(t, filepath.Join(s.app, "Contents", "mark")); got != "新しい版" {
		t.Errorf("アプリが置かれていない: %q", got)
	}
	for _, want := range []string{s.loopctl, s.app, "開き直す"} {
		if !strings.Contains(first.out, want) {
			t.Errorf("知らせに %q が無い: %s", want, first.out)
		}
	}
	for _, unwanted := range []string{"そろう", "前の版", "次にすること"} {
		if strings.Contains(first.out, unwanted) {
			t.Errorf("要らない知らせ %q が出た: %s", unwanted, first.out)
		}
	}
	before := s.files(t)
	s.env["FAKE_APP_OPEN"] = "yes"
	second := s.setup(t)
	if second.code != 0 || !strings.Contains(second.out, "終了してから開き直す") {
		t.Fatalf("2度目が落ちたか、開いたままのアプリの知らせが無い: %+v", second)
	}
	if after := s.files(t); !maps.Equal(before, after) {
		t.Errorf("2度目で中身が変わった:\n前: %q\n後: %q", before, after)
	}
}

func TestSetupChangesNothingWithoutClaudeOrWhileARunnerIsRunning(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		arrange func(*testing.T, installed)
		message string
	}{
		"claude が無い": {func(t *testing.T, s installed) {
			if err := os.Remove(filepath.Join(s.fakes, "claude")); err != nil {
				t.Fatal(err)
			}
		}, "claude が無い"},
		"ランナーが動いている": {func(_ *testing.T, s installed) {
			s.env["FAKE_PS"] = "321 /x/loopctl runner run --config c.yaml"
		}, "halt"},
		"ランナーが引数なしで動いている": {func(_ *testing.T, s installed) {
			s.env["FAKE_PS"] = "321 /x/loopctl runner"
		}, "321 /x/loopctl runner\n"},
		"形の版の名で動いている": {func(_ *testing.T, s installed) {
			s.env["FAKE_PS"] = "321 /x/loopctl-format-3 runner run --config c.yaml"
		}, "321 /x/loopctl-format-3"},
		"pgrep が失敗する": {func(t *testing.T, s installed) { s.fake(t, "pgrep", "exit 3") }, "pgrep"},
		"loopctl が別の機械用": {func(t *testing.T, s installed) {
			script(t, filepath.Join(s.pkg, "bin", "loopctl"), fakeLoopctl("別の機械用", "2"))
		}, "この機械で動かない"},
	}
	for name, c := range cases {
		name, c := name, c
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newInstalled(t)
			c.arrange(t, s)
			got := s.setup(t)
			if got.code != 1 || !strings.HasPrefix(got.errOut, "loopctl-setup: ") || !strings.Contains(got.errOut, c.message) {
				t.Errorf("1 と %q を期待する: %+v", c.message, got)
			}
			if name != "pgrep が失敗する" && name != "claude が無い" && !strings.Contains(got.errOut, "loopctl setup を流す") {
				t.Errorf("流し直し方が無い: %s", got.errOut)
			}
			if calls := s.logged(); calls != nil {
				t.Errorf("claude を呼んだ: %q", calls)
			}
			if _, err := os.Stat(s.binHome); err == nil {
				t.Error("loopctl を置いた")
			}
			if _, err := os.Stat(s.app); err == nil {
				t.Error("アプリを置いた")
			}
		})
	}
}

func TestSetupStopsAndKeepsThePreviousFilesWhenSomethingIsWrong(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		arrange func(*testing.T, installed)
		message string
		calls   int
	}{
		"ガードの版が違う": {func(_ *testing.T, s installed) { s.env["FAKE_GUARDS"] = "9.9.9" }, "npm install -g improvement-loop@latest の後に、もう一度 loopctl setup を流す", 2},
		"claude の命令が失敗する": {func(_ *testing.T, s installed) {
			s.env["FAKE_FAIL"] = "plugin update"
		}, "plugin update", 4},
		"アプリを写せない": {func(t *testing.T, s installed) {
			s.fake(t, "cp", `[ "$1" = -R ] && exit 1
exec /bin/cp "$@"`)
		}, "写せない", 4},
		"アプリを置く途中で失敗する": {func(t *testing.T, s installed) {
			s.fake(t, "mv", `case "$1" in */.loop-board.*/"Loop Board.app") exit 1 ;; esac
exec /bin/mv "$@"`)
		}, "置けない", 4},
		"アプリを置いた直後に止められる": {func(t *testing.T, s installed) {
			s.fake(t, "mv", `/bin/mv "$@" || exit 1
case "$1" in */.loop-board.*/"Loop Board.app") kill -TERM "$PPID" ;; esac`)
		}, "", 4},
		"loopctl を置く途中で失敗する": {func(t *testing.T, s installed) {
			s.fake(t, "mv", `[ "$1" = -f ] && exit 1
exec /bin/mv "$@"`)
		}, "loopctl を置けない", 4},
	}
	for name, c := range cases {
		name, c := name, c
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newInstalled(t)
			s.putPrevious(t)
			c.arrange(t, s)
			got := s.setup(t)
			if got.code != 1 || !strings.Contains(got.errOut, c.message) {
				t.Errorf("1 と %q を期待する: %+v", c.message, got)
			}
			if calls := s.logged(); !slices.Equal(calls, claudeCalls[:c.calls]) {
				t.Errorf("claude の呼び方が違う: %q", calls)
			}
			s.expectPair(t, "前の版")
		})
	}
}

func TestTheFirstSetupLeavesNoAppWithoutLoopctlWhenItStopsHalfway(t *testing.T) {
	t.Parallel()
	for name, mv := range map[string]string{
		"アプリを置いた直後に止められる": `/bin/mv "$@" || exit 1
case "$1" in */.loop-board.*/"Loop Board.app") kill -TERM "$PPID" ;; esac`,
		"loopctl を置く途中で失敗する": `[ "$1" = -f ] && exit 1
exec /bin/mv "$@"`,
	} {
		name, mv := name, mv
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newInstalled(t)
			s.fake(t, "mv", mv)
			if got := s.setup(t); got.code != 1 {
				t.Errorf("1 を期待する: %+v", got)
			}
			for path := range s.files(t) {
				if strings.Contains(path, appName) || strings.Contains(path, ".loop-board.") || strings.Contains(path, "/loopctl") {
					t.Errorf("途中で止まったのに、置いた物が残った: %s", path)
				}
			}
		})
	}
}

func TestSetupKeepsTheNewPairWhenStoppedRightAfterReplacingLoopctl(t *testing.T) {
	t.Parallel()
	s := newInstalled(t)
	s.putPrevious(t)
	s.fake(t, "mv", `/bin/mv "$@" || exit 1
[ "$1" != -f ] || kill -TERM "$PPID"`)
	if got := s.setup(t); got.code != 1 {
		t.Errorf("止められたのに 1 で終わらない: %+v", got)
	}
	s.expectPair(t, "新しい版")
}

func TestSetupNeverPutsTheAppInsideOneThatAnotherSetupHasJustPlaced(t *testing.T) {
	t.Parallel()
	s := newInstalled(t)
	s.putPrevious(t)
	s.fake(t, "mv", `case "$1" in */.loop-board.*/"Loop Board.app")
	mkdir -p "$HOME/Applications/Loop Board.app/Contents"
	printf 別の仕上げ >"$HOME/Applications/Loop Board.app/Contents/mark"
	;;
esac
exec /bin/mv "$@"`)
	if got := s.setup(t); got.code != 1 || !strings.Contains(got.errOut, "置けない") {
		t.Errorf("1 と「置けない」を期待する: %+v", got)
	}
	if got := read(t, filepath.Join(s.app, "Contents", "mark")); got != "別の仕上げ" {
		t.Errorf("別の仕上げが置いたアプリが残っていない: %q", got)
	}
	for path := range s.files(t) {
		if strings.Count(path, appName) > 1 || strings.Contains(path, ".loop-board.") {
			t.Errorf("アプリの中に入れたか、一時の物が残った: %s", path)
		}
	}
}

func TestSetupTellsHowToUpdateTheGuardsInRepositoriesOnlyWhenTheirVersionChanged(t *testing.T) {
	t.Parallel()
	const command = "claude plugin update improvement-loop-guards@improvement-loop-skills --scope local"
	s := newInstalled(t)
	if got := s.setup(t); got.code != 0 || strings.Contains(got.out, command) {
		t.Errorf("初めて入れたのに、ガードの上げ方を知らせた: %+v", got)
	}
	if err := os.Rename(filepath.Dir(s.loopctl), filepath.Join(s.binHome, "0.0.1")); err != nil {
		t.Fatal(err)
	}
	s.fake(t, "cp", "exit 1")
	if got := s.setup(t); got.code != 1 || strings.Contains(got.out, command) {
		t.Fatalf("途中で失敗するはずが通ったか、入れ終えていないのに知らせた: %+v", got)
	}
	s.fake(t, "cp", `exec /bin/cp "$@"`)
	if got := s.setup(t); got.code != 0 || !strings.Contains(got.out, command) {
		t.Errorf("ガードの版が変わったのに、上げ方の知らせが無い: %+v", got)
	}
	if got := s.setup(t); got.code != 0 || strings.Contains(got.out, command) {
		t.Errorf("版が変わっていないのに、ガードの上げ方を知らせた: %+v", got)
	}
}

func TestSetupTellsWhenTheSkillsInClaudeCodeAreAnotherVersion(t *testing.T) {
	t.Parallel()
	s := newInstalled(t)
	s.env["FAKE_SKILLS"] = "9.9.9"
	got := s.setup(t)
	if got.code != 0 {
		t.Fatalf("知らせるだけのはずが落ちた: %+v", got)
	}
	for _, want := range []string{"9.9.9", "npm install -g improvement-loop@latest"} {
		if !strings.Contains(got.out, want) {
			t.Errorf("知らせに %q が無い: %s", want, got.out)
		}
	}
}

func TestSetupLeavesTheAppAloneWithoutOneInThePackage(t *testing.T) {
	t.Parallel()
	s := newInstalled(t)
	s.env["FAKE_OS"] = "Linux"
	if err := os.RemoveAll(filepath.Join(s.pkg, appName)); err != nil {
		t.Fatal(err)
	}
	got := s.setup(t)
	if got.code != 0 || strings.Contains(got.out, "Loop Board") {
		t.Errorf("アプリの無いパッケージで落ちたか、アプリを知らせた: %+v", got)
	}
	if _, err := os.Stat(filepath.Join(s.home, "Applications")); err == nil {
		t.Error("Applications を作った")
	}
}

func TestSetupNeverMentionsTheOldWayOfInstalling(t *testing.T) {
	t.Parallel()
	body := read(t, "loopctl-setup")
	for _, unwanted := range []string{"brew", "もう一度 loopctl-setup", "次にすること"} {
		if body == "" || strings.Contains(body, unwanted) {
			t.Errorf("loopctl-setup を読めないか、%q が残っている", unwanted)
		}
	}
}

func TestSetupRefusesArgumentsItDoesNotKnow(t *testing.T) {
	t.Parallel()
	s := newInstalled(t)
	for _, args := range [][]string{{"x"}, {"--check", "x"}} {
		if got := s.run(t, s.dir, s.command, args...); got.code != 2 || !strings.Contains(got.errOut, "使い方") {
			t.Errorf("%q には 2 と使い方を期待する: %+v", args, got)
		}
	}
}

func TestSetupCheckTellsWhetherTheSetupIsNeededAndChangesNothing(t *testing.T) {
	t.Parallel()
	s := newInstalled(t)
	expect := func(when string, code int) {
		t.Helper()
		calls := s.logged()
		if got := s.run(t, s.dir, s.command, "--check"); got != (result{code: code}) {
			t.Errorf("%sは、何も出さずに %d を期待する: %+v", when, code, got)
		}
		if after := s.logged(); !slices.Equal(after, calls) {
			t.Errorf("%s、claude を呼んだ: %q", when, after)
		}
	}
	expect("仕上げの前", 3)
	for _, path := range []string{s.binHome, s.app, s.config} {
		if _, err := os.Stat(path); err == nil {
			t.Errorf("確かめただけで %s を作った", path)
		}
	}
	if got := s.setup(t); got.code != 0 {
		t.Fatalf("仕上げが落ちた: %+v", got)
	}
	expect("仕上げの後", 0)
	s.putPrevious(t)
	expect("前の版の loopctl が残っているとき", 3)
	script(t, s.loopctl, fakeLoopctl("新しい版", "0"))
	expect("同じ loopctl に戻したとき", 0)
	if err := os.RemoveAll(s.config); err != nil {
		t.Fatal(err)
	}
	expect("Claude Code の写しが無いとき", 3)
}

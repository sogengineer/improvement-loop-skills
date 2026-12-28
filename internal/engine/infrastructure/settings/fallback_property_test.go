//declscope:core

package settings

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pgregory.net/rapid"
)

func readText(t testing.TB, text string) (Settings, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("reports-dir: /r\nproject-dir: /p\n"+text), 0o600); err != nil {
		t.Fatal(err)
	}
	return Read(path)
}

func TestTheFallbackSettingReadsAsTheModelDefaultOrOff(t *testing.T) {
	cases := []struct {
		name, line, want string
	}{
		{"書かない", "", "fable"}, {"モデル", "second-opinion-fallback: opus\n", "opus"}, {"空", "second-opinion-fallback: \"\"\n", ""},
		{"none", "second-opinion-fallback: none\n", ""}, {"None", "second-opinion-fallback: None\n", ""}, {"null", "second-opinion-fallback: null\n", ""},
		{"キーだけ", "second-opinion-fallback:\n", ""},
	}
	for _, c := range cases {
		s, err := readText(t, "second-opinion-command: codex exec\n"+c.line)
		if err != nil || s.Fallback != c.want {
			t.Errorf("%s: 代わりのモデル %q（期待 %q）%v", c.name, s.Fallback, c.want, err)
		}
	}
}

var (
	wraps = []string{"{}", "env {}", "env FOO=1 {}", "env -u HOME {}", "env -uHOME {}", "env --unset FOO {}", "env --unset=FOO {}", "env --chdir /x {}", "env -C /x {}",
		"env -i {}", "env -- {}", "env -S '{}'", "env --split-string='{}'", "nice -n 5 {}", "nice -5 {}", "nice -n5 {}", "nice --adjustment 5 {}", "nice --adjustment=5 {}",
		"timeout 600 {}", "timeout -k 5 600 {}", "timeout --signal KILL 600 {}", "timeout --signal=KILL 600 {}", "timeout -sKILL 600 {}",
		"timeout --foreground --kill-after 5 600 {}", "stdbuf -oL {}", "stdbuf --output L {}", "nohup {}", "command {}", "exec -a n {}", "nohup nice -n 5 env FOO=1 {}"}
	unknownWraps = []string{"timeout --frobnicate 600 {}", "env -Z {}", "nice --what 5 {}", "exec -x {}", "timeout --signal", "env -S"}
	prefixes     = []string{"", "/usr/local/bin/", "/opt/homebrew/bin/"}
	clis         = map[string]string{"codex": "codex exec --sandbox read-only", "claude": "claude -p --effort medium"}
)

func TestTheFallbackIsRefusedExactlyWhenItRunsTheSameCliAsTheIndependentReviewEvenBehindAWrapper(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		wrap := func(label string) (string, bool) {
			if rapid.Float64Range(0, 1).Draw(rt, label+"u") < 0.15 {
				return rapid.SampledFrom(unknownWraps).Draw(rt, label+"w"), true
			}
			return rapid.SampledFrom(wraps).Draw(rt, label+"w"), false
		}
		wrap1, unknown1 := wrap("a")
		wrap2, unknown2 := wrap("b")
		cli1, cli2 := rapid.SampledFrom([]string{"codex", "claude"}).Draw(rt, "cli1"), rapid.SampledFrom([]string{"codex", "claude"}).Draw(rt, "cli2")
		review := strings.Replace(wrap1, "{}", rapid.SampledFrom(prefixes).Draw(rt, "p1")+clis[cli1], 1)
		agent := strings.Replace(wrap2, "{}", rapid.SampledFrom(prefixes).Draw(rt, "p2")+clis[cli2], 1)
		s, err := readText(t, "second-opinion-command: \""+review+"\"\nharness:\n  runner:\n    command: \""+agent+"\"\n")
		if err != nil {
			rt.Fatal(err)
		}
		wantOff := unknown1 || unknown2 || cli1 == cli2
		if (s.Fallback == "") != wantOff {
			rt.Fatalf("独立レビュー %q・代わりの席の起動 %q の代える決め %q が同じ CLI かの決まりと違う", review, agent, s.Fallback)
		}
		if !unknown1 && Program(review) != cli1 {
			rt.Fatalf("独立レビューの CLI の名前 %q が %s でない（前置きを剥がしていない）", Program(review), cli1)
		}
	})
}

func TestAClaudeLaunchWithAnotherOutputFormatIsRefusedAndOtherLaunchesAreNot(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		program := rapid.SampledFrom([]string{"claude", "env A=1 claude", "codex", "other"}).Draw(rt, "program")
		format := rapid.SampledFrom([]string{"", "--output-format stream-json", "--output-format=stream-json", "--output-format json", "--output-format=text", "--output-format"}).Draw(rt, "format")
		command := strings.TrimSpace(program + " -p " + format)
		_, err := readText(t, "harness:\n  runner:\n    command: \""+command+"\"\n")
		refused := strings.HasSuffix(program, "claude") && strings.Contains(format, "--output-format") && !strings.Contains(format, "stream-json")
		if (err != nil) != refused {
			rt.Fatalf("起動の文 %q の断り %v（期待 %v）", command, err, refused)
		}
	})
}

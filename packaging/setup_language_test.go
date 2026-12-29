//declscope:core

package packaging

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const quoted = `"(?:[^"\\]|\\.)*"`

var (
	spokenLine = regexp.MustCompile(`\b(?:say|warn|fail) (` + quoted + `)(?: (?:\\\n\s*)?(` + quoted + `))?`)
	japanese   = regexp.MustCompile(`[\p{Hiragana}\p{Katakana}\p{Han}、。（）]`)
)

func TestEverySentenceOfSetupHasAnEnglishPair(t *testing.T) {
	t.Parallel()
	body := read(t, "loopctl-setup")
	lines := spokenLine.FindAllStringSubmatch(body, -1)
	if want := strings.Count(body, "say \"") + strings.Count(body, "warn \"") + strings.Count(body, "fail \""); len(lines) != want || want < 20 {
		t.Fatalf("文を読み落とした: %d 件（%d 件のはず）", len(lines), want)
	}
	for _, line := range lines {
		if line[2] == "" || japanese.MatchString(line[2]) {
			t.Errorf("英語の文が無いか、日本語が混じる: %s", line[0])
		}
	}
}

func TestSetupSpeaksOnlyEnglishWhenAsked(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		arrange func(*testing.T, installed)
		args    []string
		message string
		code    int
	}{
		"通しで済む": {func(t *testing.T, s installed) {
			s.env["FAKE_APP_OPEN"], s.env["FAKE_SKILLS"] = "yes", "9.9.9"
			script(t, filepath.Join(s.binHome, "0.0.1", "loopctl"), fakeLoopctl("前の版", "0"))
		}, nil, "Installed: ", 0},
		"知らない引数":        {func(*testing.T, installed) {}, []string{"x"}, "Usage: ", 2},
		"ランナーが動いている":    {func(_ *testing.T, s installed) { s.env["FAKE_PS"] = "321 /x/loopctl runner" }, nil, "The runner is still running", 1},
		"claude が失敗する":  {func(_ *testing.T, s installed) { s.env["FAKE_FAIL"] = "plugin update" }, nil, "plugin update", 1},
		"ガードの版が違う":      {func(_ *testing.T, s installed) { s.env["FAKE_GUARDS"] = "" }, nil, "unreadable", 1},
		"loopctl を写せない": {func(t *testing.T, s installed) { s.fake(t, "cp", "exit 1") }, nil, "Check that you can write there", 1},
		"パッケージが欠けている": {func(t *testing.T, s installed) {
			if err := os.Remove(filepath.Join(s.pkg, "libexec", "version")); err != nil {
				t.Fatal(err)
			}
		}, []string{"--check"}, "npm install -g improvement-loop@latest", 1},
	} {
		name, c := name, c
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newInstalled(t)
			c.arrange(t, s)
			got := s.run(t, s.dir, s.command, append([]string{"--lang=en"}, c.args...)...)
			said := strings.ReplaceAll(got.out+got.errOut, s.dir, "")
			if got.code != c.code || !strings.Contains(said, c.message) || japanese.MatchString(said) {
				t.Errorf("%d と %q を英語だけで期待する: %+v", c.code, c.message, got)
			}
		})
	}
}

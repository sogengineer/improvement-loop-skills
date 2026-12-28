package hookio

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestPathHelpersFollowPythonPosixpath(t *testing.T) {
	for in, want := range map[string]string{"": ".", "a//b/./c/..": "a/b", "//a/b": "//a/b", "///a": "/a", "/../a": "/a", "../x/..": "..", "a/../..": ".."} {
		if got := Normpath(in); got != want {
			t.Errorf("Normpath(%q) = %q、Python は %q", in, got, want)
		}
	}
	if got := Join("a/", "b", "/c", "d"); got != "/c/d" {
		t.Errorf("Join = %q", got)
	}
	if head, tail := Split("/a/b//c"); head != "/a/b" || tail != "c" {
		t.Errorf("Split = %q %q", head, tail)
	}
	if got, ok := Commonpath("/work/a/b", "/work/a"); !ok || got != "/work/a" {
		t.Errorf("Commonpath = %q %v", got, ok)
	}
	if _, ok := Commonpath("/a", "a"); ok {
		t.Error("絶対と相対を混ぜても断らない")
	}
	if got, err := Relpath("/a/b/c", "/a/x"); err != nil || got != "../b/c" {
		t.Errorf("Relpath = %q", got)
	}
}

func TestRealpathKeepsTheMissingTailAndFollowsLinks(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "real"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "real"), filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	if got, err := Realpath(root + "/link/無い/../x"); err != nil || got != root+"/real/x" {
		t.Errorf("Realpath = %q", got)
	}
}

func TestSplitLinesAndStripUsePythonLineBreaksAndSpaces(t *testing.T) {
	if got := SplitLines("a\r\nb\rc\x1cd e\n"); !reflect.DeepEqual(got, []string{"a", "b", "c", "d", "e"}) {
		t.Errorf("SplitLines = %q", got)
	}
	if got := Strip("\x1f　 x \u0085"); got != "x" {
		t.Errorf("Strip = %q", got)
	}
}

func TestValuesCompareAndTestLikePython(t *testing.T) {
	if !Equal(true, json.Number("1")) || !Equal(json.Number("1"), json.Number("1.0")) || Equal("1", json.Number("1")) {
		t.Error("数と真偽の比べが Python と違う")
	}
	if Truthy(json.Number("0.0")) || Truthy("") || Truthy([]any{}) || !Truthy(json.Number("2")) {
		t.Error("真偽の見方が Python と違う")
	}
	if !IsDigits("１２") || !IsDigits("²") || IsDigits("") || IsDigits("1a") {
		t.Error("isdigit の見方が Python と違う")
	}
}

func TestBrokenInputIsReadAsNothingAndACrashLeavesNoStack(t *testing.T) {
	for _, in := range []string{"", "{書きかけ", "{} {}", "\xff"} {
		if _, ok := Load([]byte(in)); ok {
			t.Errorf("%q を読めたことにした", in)
		}
	}
	var out, errOut bytes.Buffer
	code := Run("x", func([]byte, Env, io.Writer, io.Writer) (int, error) { _, err := MustDict([]any{}); return 0, err }, strings.NewReader("[]"), Env{}, &out, &errOut)
	if code != 1 || strings.Contains(errOut.String(), "goroutine") || !strings.HasPrefix(errOut.String(), "x: ") {
		t.Errorf("落ちたときの終わり方: %d %q", code, errOut.String())
	}
	errOut.Reset()
	runtimeFailure := func(stdin []byte, _ Env, _, _ io.Writer) (int, error) { return []int{}[len(stdin)], nil }
	if code := Run("x", runtimeFailure, strings.NewReader("[]"), Env{}, &out, &errOut); code != 1 || !strings.HasPrefix(errOut.String(), "x: 入力を扱えずに止まった（") {
		t.Errorf("実行時の失敗の終わり方: %d %q", code, errOut.String())
	}
}

func TestAPatternGoCannotReadIsRefusedInPlainWords(t *testing.T) {
	for _, pattern := range []string{`\.py(?=$)`, `\.go\Z`, `(?<=src/)a`, `(?<!x)a`, `a(?#note)`, "("} {
		re, refusal := PathPattern(Env{"LOOP_CODE_PATHS_REGEX": pattern}, "LOOP_CODE_PATHS_REGEX", nil)
		if re != nil || !strings.Contains(refusal, "LOOP_CODE_PATHS_REGEX") || !strings.Contains(refusal, "設定の値を直す") {
			t.Errorf("%q: 断らない（%q）", pattern, refusal)
		}
	}
}

func TestAPatternIsReadWithTheMeaningOfGoRegexp(t *testing.T) {
	for _, c := range []struct {
		pattern, path string
		match         bool
	}{
		{`\d\.ts$`, "a1.ts", true},
		{`\d\.ts$`, "a１.ts", false},
		{`^\w+\.go$`, "é.go", false},
		{`\.txt$`, "a.txt", true},
		{`\.txt$`, "a.txt\n", false},
		{`(?i)\.TS$`, "a.ts", true},
	} {
		re, refusal := PathPattern(Env{"K": c.pattern}, "K", nil)
		if refusal != "" || re.MatchString(c.path) != c.match {
			t.Errorf("%q を %q に当てた結果が %v でない（%q）", c.pattern, c.path, c.match, refusal)
		}
	}
	if re, refusal := PathPattern(Env{}, "K", nil); re != nil || refusal != "" {
		t.Error("未設定のときに既定を返さない")
	}
}

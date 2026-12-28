package shlex

import (
	"bytes"
	"encoding/json"
	"errors"
	"math/rand"
	"os/exec"
	"reflect"
	"testing"
)

const pythonSplit = `import json, shlex, sys
out = []
for s in json.load(sys.stdin):
    try:
        out.append({"words": shlex.split(s)})
    except ValueError as e:
        out.append({"error": str(e)})
json.dump(out, sys.stdout)
`

var pythonErrors = map[string]error{"No closing quotation": ErrNoClosingQuotation, "No escaped character": ErrNoEscapedCharacter}

type answer struct {
	Words []string `json:"words"`
	Error string   `json:"error"`
}

func pythonAnswers(t *testing.T, inputs []string) []answer {
	t.Helper()
	data, err := json.Marshal(inputs)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("python3", "-c", pythonSplit)
	cmd.Stdin = bytes.NewReader(data)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("見本の python3 を起こせない: %v", err)
	}
	var answers []answer
	if err := json.Unmarshal(out, &answers); err != nil {
		t.Fatal(err)
	}
	return answers
}

func samples() []string {
	fixed := []string{"", " ", "a b  c", "'a b' \"c d\"", `a\ b`, `"a\"b"`, `"a\b"`, `'a\b'`, `a\`, `"a`, `'a`, `''`, `""`,
		"a''b", `"" x`, "\t\na\r", `\\`, `"\\"`, `gh pr merge --repo owner/name 1 --body "text --repo x"`, "日本語 'の 語'",
		`a"b c"d`, `"$(x)"`, "'it''s'", `"\$x"`, `x\"y`, "a b", "a\x0bb", "a\x0cb"}
	rng := rand.New(rand.NewSource(20261217))
	alphabet := []rune{'a', 'b', ' ', '\t', '\n', '\'', '"', '\\', '$', 'あ'}
	for i := 0; i < 500; i++ {
		n := rng.Intn(12)
		s := make([]rune, n)
		for j := range s {
			s[j] = alphabet[rng.Intn(len(alphabet))]
		}
		fixed = append(fixed, string(s))
	}
	return fixed
}

func TestSplitMatchesPythonShlexSplitOnFixedAndRandomInputs(t *testing.T) {
	inputs := samples()
	answers := pythonAnswers(t, inputs)
	for i, s := range inputs {
		got, err := Split(s)
		want := answers[i]
		switch {
		case want.Error != "":
			if sentinel := pythonErrors[want.Error]; sentinel == nil || !errors.Is(err, sentinel) {
				t.Errorf("%q: Python は %q で断るが Go は %q・%v", s, want.Error, got, err)
			}
		case err != nil:
			t.Errorf("%q: Python は %q だが Go は %v", s, want.Words, err)
		case !reflect.DeepEqual(nilToEmpty(got), nilToEmpty(want.Words)):
			t.Errorf("%q: Python は %q だが Go は %q", s, want.Words, got)
		}
	}
}

func nilToEmpty(words []string) []string {
	if words == nil {
		return []string{}
	}
	return words
}

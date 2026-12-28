//declscope:core

package tlacheck

import (
	"os"
	"path/filepath"
	"testing"
)

func verdictFrom(t *testing.T, text string) string {
	t.Helper()
	trace, err := parseTrace(text)
	if err != nil {
		t.Fatal(err)
	}
	return verdict{name: "Spec", properties: []string{"Safe", "Live"}, states: parseStates(text), broken: brokenProperty(text), trace: trace, actions: parseActions(text)}.report()
}

func TestReportMatchesTheGolden(t *testing.T) {
	text, err := os.ReadFile(filepath.Join("testdata", "violation.txt"))
	if err != nil {
		t.Fatal(err)
	}
	got := verdictFrom(t, string(text)) + "\n"
	golden, err := os.ReadFile(filepath.Join("testdata", "report.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if got != string(golden) {
		t.Fatalf("見本と違う\n--- 見本\n%s\n--- 今\n%s", golden, got)
	}
}

func TestFingerprintFailuresAndBrokenProperties(t *testing.T) {
	names := fingerprintFailures("digest MISMATCH x\nfailed to resolve source metadata for docker.io/lib/x:1@sha256:ab")
	if len(names) != 2 || names[0] != "検査器（tla2tools.jar）" || names[1] != "土台のイメージ（docker.io/lib/x:1）" {
		t.Fatalf("%v", names)
	}
	for text, want := range map[string]string{
		"Temporal properties were violated": "（時間の性質）", "Action property Foo is violated": "Foo",
		"Deadlock reached": "行き止まり（次の状態が無い）", "ok": "", "Invariant Bar is violated": "Bar",
	} {
		if got := brokenProperty(text); got != want {
			t.Fatalf("%q: %q", text, got)
		}
	}
}

func TestParseTraceRejectsABrokenValue(t *testing.T) {
	if _, err := parseTrace("State 1: <Init>\n/\\ x = [a |-> \n"); err == nil {
		t.Fatal("値が途中で終わる反例は誤りにする")
	}
}

package main

import (
	"encoding/json"
	"os"
	"testing"
)

func TestSharedSamplesSeparateReasonsFromLabelsAndJoinedLines(t *testing.T) {
	data, err := os.ReadFile("testdata/comment-why/samples.json")
	if err != nil {
		t.Fatal(err)
	}
	var samples struct{ Stopped, Passed, QuietFiles, ReportedFiles []string }
	if err := json.Unmarshal(data, &samples); err != nil || len(samples.Stopped) == 0 || len(samples.Passed) == 0 ||
		len(samples.QuietFiles) == 0 || len(samples.ReportedFiles) == 0 {
		t.Fatalf("見本が読めないか空: %v", err)
	}
	for _, reason := range samples.Stopped {
		if commentWhyProblem(reason) == "" {
			t.Errorf("理由でない物を通した: %q", reason)
		}
	}
	for _, reason := range samples.Passed {
		if problem := commentWhyProblem(reason); problem != "" {
			t.Errorf("理由を落とした: %q の %s", reason, problem)
		}
	}
	comments := func(text string) []Violation {
		root := writeFiles(t, map[string]string{"go.mod": "module sample\n\ngo 1.21\n", "a.go": "package sample\n\n" + text + "\nfunc Run() {}\n"})
		return byRule(Lint(root, DefaultConfig()), "comment-why")
	}
	for _, text := range samples.QuietFiles {
		if got := comments(text); len(got) != 0 {
			t.Errorf("%q: %v", text, got)
		}
	}
	for _, text := range samples.ReportedFiles {
		if len(comments(text)) == 0 {
			t.Errorf("%q を通した", text)
		}
	}
}

func TestSharedSamplesSeparateDocumentRefsFromPlainNumbers(t *testing.T) {
	data, err := os.ReadFile("testdata/comment-no-refs/samples.json")
	if err != nil {
		t.Fatal(err)
	}
	var samples struct{ Refs, Plain []string }
	if err := json.Unmarshal(data, &samples); err != nil || len(samples.Refs) == 0 || len(samples.Plain) == 0 {
		t.Fatalf("見本が読めないか空: %v", err)
	}
	for _, text := range samples.Refs {
		if commentFindDocumentRef(text) == "" {
			t.Errorf("番号を見逃した: %q", text)
		}
	}
	for _, text := range samples.Plain {
		if ref := commentFindDocumentRef(text); ref != "" {
			t.Errorf("番号でない物を落とした: %q の %q", text, ref)
		}
	}
}

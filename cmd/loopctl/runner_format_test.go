package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunnerReachesTheFormatPinOnAnOldFormatLoop(t *testing.T) {
	dir := t.TempDir()
	harness := filepath.Join(dir, "reports", "harness")
	config := filepath.Join(dir, "config.yaml")
	body := "reports-dir: " + filepath.Join(dir, "reports") + "\nproject-dir: " + filepath.Join(dir, "proj") + "\nworktrees-dir: " + filepath.Join(dir, "wt") + "\nrounds: 1\n"
	old := `{"format":1,"kind":"booted","at":"2026-12-01T00:00:00Z"}` + "\n"
	record := filepath.Join(harness, "go-runner.jsonl")
	if err := os.MkdirAll(harness, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(config, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(record, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if code := runRunner([]string{"status", "--config", config}, nil, &out, &errOut); code != 0 || !strings.Contains(out.String(), "format_binary_missing") {
		t.Fatalf("版の固定まで行かない: %d %q %q", code, out.String(), errOut.String())
	}
	if got, err := os.ReadFile(record); err != nil || string(got) != old {
		t.Fatalf("古い形の記録を書き換えた: %q", got)
	}
}

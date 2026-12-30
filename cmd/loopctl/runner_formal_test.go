package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/settings"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/recordfile"
)

func TestOnlyAFormalCheckLoopGetsALongerDesignLease(t *testing.T) {
	for written, want := range map[string]time.Duration{"": 0, "off": 0, "auto": time.Hour} {
		dir := t.TempDir()
		config := filepath.Join(dir, "config.yaml")
		body := "reports-dir: " + filepath.Join(dir, "reports") + "\nproject-dir: " + dir + "\nworktrees-dir: " + filepath.Join(dir, "wt") + "\nrounds: 1\n"
		if written != "" {
			body += "harness:\n  formal-check: " + written + "\n"
		}
		if err := os.WriteFile(config, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		s, err := settings.Read(config)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(s.Loop, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(settings.Pinned(s.Loop), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		record := recordfile.NewRecordFile(settings.Record(s.Loop), func() domain.Instant { return 1 }, nil)
		if _, err := record.Append(domain.NewLoopStartedEntry(1, "v", "d", 1)); err != nil {
			t.Fatal(err)
		}
		got, ok, err := runnerChooseEngine(config)
		if err != nil || !ok || got.Leases[domain.StepDesign] != want {
			t.Fatalf("%q のリース: %v %v %v", written, got.Leases[domain.StepDesign], ok, err)
		}
	}
}

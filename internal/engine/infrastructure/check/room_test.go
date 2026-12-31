//go:build unix

package check

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestTheBudgetOfThisRepositoryIsReadEvenWhenTheCommandFails(t *testing.T) {
	sample, err := filepath.Abs(filepath.Join("testdata", "room.json"))
	if err != nil {
		t.Fatal(err)
	}
	limits, err := Room{Command: "cat '" + sample + "'; exit 1", Env: os.Environ()}.Measure(context.Background(), t.TempDir())
	if err != nil || len(limits) != 6 {
		t.Fatalf("%+v %v", limits, err)
	}
	if l := limits[1]; l.ID != "engine_lines" || l.Value != 17556 || l.Limit != 18000 || l.Label == "" {
		t.Errorf("読み違い: %+v", l)
	}
}

func TestAnUnusableBudgetCommandIsAnError(t *testing.T) {
	for name, command := range map[string]string{
		"起こせない":    "no-such-command-for-the-loop",
		"JSON でない": "echo ok",
		"空の並び":     "echo '[]'",
		"欄の欠け":     `echo '[{"id":"a","label":"b","value":1}]'`,
		"id の重なり":  `echo '[{"id":"a","label":"b","value":1,"limit":2},{"id":"a","label":"c","value":1,"limit":2}]'`,
		"id が空":    `echo '[{"id":"","label":"b","value":1,"limit":2}]'`,
	} {
		if limits, err := (Room{Command: command, Env: os.Environ()}).Measure(context.Background(), t.TempDir()); err == nil {
			t.Errorf("%s: 読めた %+v", name, limits)
		}
	}
}

func TestABudgetCommandThatDoesNotFinishIsAnError(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if limits, err := (Room{Command: "echo '[]'", Env: os.Environ()}).Measure(ctx, t.TempDir()); err == nil {
		t.Errorf("終わらないのに読めた %+v", limits)
	}
}

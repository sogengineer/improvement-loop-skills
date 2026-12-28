//declscope:core

package checkplan

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func selectionTable(t *testing.T) string {
	t.Helper()
	body, err := os.ReadFile(filepath.Join("testdata", "stage2-check-plan.json"))
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func matchesGolden(t *testing.T, w *world, name string, args []string) {
	t.Helper()
	golden(t, name, w.runGo(t, args...))
}

func TestImpactVerifyAndHeavyMatchTheGolden(t *testing.T) {
	cases := []scenario{
		{"clean", func(t *testing.T, w *world) { writeFile(t, w.repo, "README.md", "# c\n") }, nil},
		{"empty", func(t *testing.T, w *world) {}, nil},
		{"unmatched", func(t *testing.T, w *world) {
			writeFile(t, w.repo, "README.md", "# c\n")
			writeFile(t, w.repo, "stray/a.bin", "x")
		}, nil},
		{"catch-all-group", func(t *testing.T, w *world) { writeFile(t, w.repo, "skills/improvement-loop/board/other.xyz", "x") }, nil},
		{"version-only-fixture", func(t *testing.T, w *world) {
			writeFile(t, w.repo, "skills/improvement-loop/board/test/fixtures/x.board.json", "{\"core_version\": \"9\", \"rows\": [1]}\n")
		}, nil},
	}
	for _, s := range cases {
		t.Run("verify/"+s.name, func(t *testing.T) {
			w := newWorld(t, selectionTable(t))
			s.edit(t, w)
			matchesGolden(t, w, "verify-"+s.name, []string{"verify", "--base", "main"})
		})
	}
	t.Run("verify/base-missing", func(t *testing.T) {
		matchesGolden(t, newWorld(t, selectionTable(t)), "verify-base-missing", []string{"verify", "--base", "nonexistent"})
	})
	t.Run("heavy", func(t *testing.T) {
		matchesGolden(t, newWorld(t, selectionTable(t)), "heavy", []string{"heavy"})
	})
}

const runsSample = `{"started":"2026-12-18T09:00:00+09:00","finished":"x","seconds":100,"root":"/w/theme-a","head":"h","trees":{"work":"abcdef123456","index":"i","head":"h"},"stage":"pr","files":3,"exit_code":1,"checks":[{"check":"U1","result":"failed","seconds":30.5,"from":null},{"check":"T1","result":"ran","seconds":1500,"from":null}]}
{"started":"2026-12-18T10:00:00+09:00","root":"/w/theme-a/","trees":{"work":"abcdef123456","index":"i","head":"h"},"stage":"pr","exit_code":0,"checks":[{"check":"U1","result":"ran","seconds":290},{"check":"T1","result":"reused","seconds":0},{"check":"M1","result":"partly","seconds":400},{"check":"C1","result":"ran","seconds":3}]}

{"started":"2026-12-18T11:00:00+09:00","root":"/w/theme-b","stage":"check","exit_code":0,"checks":[{"check":"U1","result":"ran","seconds":600},{"check":"U2","result":"ran","seconds":80.25}]}
[1,2]
{"no":"checks"}
壊れた行
`

func TestTimesMatchTheGolden(t *testing.T) {
	w := newWorld(t, selectionTable(t))
	path := filepath.Join(t.TempDir(), "runs.jsonl")
	if err := os.WriteFile(path, []byte(runsSample), 0o644); err != nil {
		t.Fatal(err)
	}
	matchesGolden(t, w, "times", []string{"times", "--runs", path})
	missing := filepath.Join(t.TempDir(), "none.jsonl")
	got := w.runGo(t, "times", "--runs", missing)
	golden(t, "times-missing", replacePath(got, missing))
}

func replacePath(text, path string) string {
	return strings.ReplaceAll(text, path, "<path>")
}

func TestQuarantineMatchesTheGolden(t *testing.T) {
	today := "2026-12-19"
	records := map[string]string{
		"empty": `{"limits":{"max_entries":5,"max_days":14},"entries":[]}`,
		"over-count": `{"limits":{"max_entries":1,"max_days":14},"entries":[` +
			`{"check":"U1","test":"a","since":"2026-12-19","request":"r"},{"check":"U1","test":"b","since":"2026-12-19","request":"r"}]}`,
		"expired":   `{"limits":{"max_entries":5,"max_days":14},"entries":[{"check":"U1","test":"a","since":"2026-12-01","request":"r"}]}`,
		"future":    `{"limits":{"max_entries":5,"max_days":14},"entries":[{"check":"U1","test":"a","since":"2027-01-01","request":"r"}]}`,
		"duplicate": `{"limits":{"max_entries":5,"max_days":14},"entries":[{"check":"U1","test":"a","since":"2026-12-19","request":"r"},{"check":"U1","test":"a","since":"2026-12-18","request":"r"}]}`,
		"bad-shape": `{"limits":{"max_entries":5,"max_days":14},"entries":[{"check":"U1"}]}`,
		"no-limits": `{"entries":[]}`,
		"not-a-map": `[]`,
	}
	for name, record := range records {
		t.Run("verify/"+name, func(t *testing.T) {
			w := newWorld(t, selectionTable(t))
			path := filepath.Join(t.TempDir(), "q.json")
			writeFile(t, filepath.Dir(path), filepath.Base(path), record)
			matchesGolden(t, w, "quarantine-verify-"+name, []string{"quarantine", "verify", "--today", today, "--record", path})
		})
	}
	t.Run("detect", func(t *testing.T) {
		w := newWorld(t, selectionTable(t))
		path := filepath.Join(t.TempDir(), "runs.jsonl")
		if err := os.WriteFile(path, []byte(runsSample), 0o644); err != nil {
			t.Fatal(err)
		}
		matchesGolden(t, w, "quarantine-detect", []string{"quarantine", "detect", "--runs", path})
	})
	t.Run("add", func(t *testing.T) { checkAdd(t, today) })
}

func checkAdd(t *testing.T, today string) {
	steps := [][]string{
		{"--check", "U1", "--test", "t.A", "--request", "r1"},
		{"--check", "U1", "--test", "t.A", "--request", "r1"},
		{"--check", "U2", "--test", "t.B", "--request", "r2"},
		{"--test", "t.C"},
	}
	w := newWorld(t, selectionTable(t))
	record := filepath.Join(t.TempDir(), "go.json")
	writeFile(t, filepath.Dir(record), filepath.Base(record), `{"limits":{"max_entries":2,"max_days":14},"entries":[]}`)
	for i, step := range steps {
		got := w.runGo(t, append([]string{"quarantine", "add", "--today", today, "--record", record}, step...)...)
		golden(t, "quarantine-add-"+string(rune('a'+i)), got)
	}
	body, err := os.ReadFile(record)
	if err != nil {
		t.Fatal(err)
	}
	golden(t, "quarantine-add-record", string(body))
}

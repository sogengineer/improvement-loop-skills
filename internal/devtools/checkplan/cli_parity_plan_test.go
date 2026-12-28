//declscope:core

package checkplan

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type scenario struct {
	name string
	edit func(t *testing.T, w *world)
	args []string
}

func replaceInTable(t *testing.T, w *world, from, to string) {
	t.Helper()
	path := filepath.Join(w.repo, "tools", "check-plan.json")
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), from) {
		t.Fatalf("表に %q が無い", from)
	}
	writeFile(t, w.repo, "tools/check-plan.json", strings.Replace(string(body), from, to, 1))
}

func scenarios() []scenario {
	return []scenario{
		{"empty-diff", func(t *testing.T, w *world) {}, nil},
		{"screen-source", func(t *testing.T, w *world) {
			writeFile(t, w.repo, "skills/improvement-loop/board/src/a.ts", "export const a = 2\n")
		}, nil},
		{"logic-test-and-doc", func(t *testing.T, w *world) {
			writeFile(t, w.repo, "skills/improvement-loop/board/test/domain/a.test.ts", "b\n")
			writeFile(t, w.repo, "README.md", "# changed\n")
		}, nil},
		{"fixture-version-only", func(t *testing.T, w *world) {
			writeFile(t, w.repo, "skills/improvement-loop/board/test/fixtures/x.board.json", "{\"core_version\": \"2\", \"rows\": [1]}\n")
		}, nil},
		{"fixture-content", func(t *testing.T, w *world) {
			writeFile(t, w.repo, "skills/improvement-loop/board/test/fixtures/x.board.json", "{\"core_version\": \"2\", \"rows\": [2]}\n")
		}, nil},
		{"go-and-new-go", func(t *testing.T, w *world) {
			writeFile(t, w.repo, "internal/a/a.go", "package a\n// x\n")
			writeFile(t, w.repo, "internal/b/b.go", "package b\n")
		}, nil},
		{"unmatched-new-file", func(t *testing.T, w *world) { writeFile(t, w.repo, "stray/x.bin", "x") }, nil},
		{"deleted-file", func(t *testing.T, w *world) {
			if err := os.Remove(filepath.Join(w.repo, "tests", "test_x.py")); err != nil {
				t.Fatal(err)
			}
		}, nil},
		{"dependency-definition", func(t *testing.T, w *world) {
			writeFile(t, w.repo, "skills/improvement-loop/board/package.json", "{\"a\": 1}\n")
		}, nil},
		{"spec-change", func(t *testing.T, w *world) {
			writeFile(t, w.repo, "internal/runner/spec/Runner.tla", "---- MODULE Runner ----\n\\* x\n====\n")
		}, nil},
		{"docker-files", func(t *testing.T, w *world) {
			writeFile(t, w.repo, "skills/improvement-loop/board/Dockerfile", "FROM z\n")
		}, nil},
		{"stage-check", func(t *testing.T, w *world) {
			writeFile(t, w.repo, "skills/improvement-loop/board/src/a.ts", "export const a = 3\n")
		}, []string{"--stage", "check"}},
		{"all-flag", func(t *testing.T, w *world) { writeFile(t, w.repo, "README.md", "# changed\n") }, []string{"--all"}},
		{"base-missing", func(t *testing.T, w *world) { writeFile(t, w.repo, "README.md", "# changed\n") }, []string{"--base", "nonexistent"}},
		{"chrome-changed", func(t *testing.T, w *world) {
			writeFile(t, w.repo, "README.md", "# changed\n")
			writeFile(t, w.cache, "improvement-loop/check-plan/chrome-version", "Old Chrome 0.1\n")
		}, nil},
		{"chrome-unrecorded", func(t *testing.T, w *world) {
			writeFile(t, w.repo, "README.md", "# changed\n")
			if err := os.Remove(filepath.Join(w.cache, "improvement-loop", "check-plan", "chrome-version")); err != nil {
				t.Fatal(err)
			}
		}, nil},
		{"table-check-definition", func(t *testing.T, w *world) {
			replaceInTable(t, w, `"label": "核の unittest"`, `"label": "核の unittest 改"`)
		}, nil},
		{"table-row-changed", func(t *testing.T, w *world) {
			replaceInTable(t, w, `"TLA": ["U1", "U2", "M1"]`, `"TLA": ["U1", "U2"]`)
		}, nil},
		{"table-other-key", func(t *testing.T, w *world) {
			replaceInTable(t, w, `"base_default": "main"`, `"base_default": "develop"`)
		}, nil},
		{"table-glob-moves-a-file", func(t *testing.T, w *world) {
			replaceInTable(t, w, `"CHANGELOG.md", "README.md"`, `"CHANGELOG.md"`)
		}, nil},
		{"table-all-group-redefined", func(t *testing.T, w *world) { replaceInTable(t, w, `"DEP": "all"`, `"DEP": ["C1"]`) }, nil},
		{"table-with-source-change", func(t *testing.T, w *world) {
			replaceInTable(t, w, `"label": "核の unittest"`, `"label": "核の unittest 改"`)
			writeFile(t, w.repo, "skills/improvement-loop/board/src/a.ts", "export const a = 4\n")
		}, nil},
	}
}

func TestPlanMatchesTheGoldenOnEveryScenario(t *testing.T) {
	current, err := os.ReadFile(filepath.Join("testdata", "main-check-plan.json"))
	if err != nil {
		t.Fatal(err)
	}
	tables := map[string]string{"main": string(current)}
	selection, err := os.ReadFile(filepath.Join("testdata", "stage2-check-plan.json"))
	if err != nil {
		t.Fatal(err)
	}
	tables["stage2"] = string(selection)
	for tableName, table := range tables {
		for _, s := range scenarios() {
			t.Run(tableName+"/"+s.name, func(t *testing.T) {
				w := newWorld(t, table)
				s.edit(t, w)
				args := append([]string{"plan"}, s.args...)
				got := w.runGo(t, args...)
				golden(t, "plan-"+tableName+"-"+s.name, got)
			})
		}
	}
}

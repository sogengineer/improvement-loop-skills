//declscope:core

package checkplan

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/devtools/checkplan/infrastructure/clock"
)

type fakeWorktree struct {
	base        string
	hasBase     bool
	changed     []string
	changedErr  error
	deleted     []string
	listed      []string
	files       []string
	specs       []string
	working     map[string]string
	atRevision  map[string]string
	tree        trees
	treeProblem string
	head        string
}

func newFakeWorktree() *fakeWorktree {
	return &fakeWorktree{working: map[string]string{"go.mod": "module x"}, atRevision: map[string]string{}, base: "0123456789abcdef", hasBase: true,
		tree: trees{work: "w1", index: "i1", head: "h1"}, head: "head1"}
}

func (w *fakeWorktree) mergeBase(string) (string, bool) { return w.base, w.hasBase }
func (w *fakeWorktree) changedFiles(string) ([]string, error) {
	return append([]string(nil), w.changed...), w.changedErr
}
func (w *fakeWorktree) deletedFiles(string) ([]string, error) {
	return append([]string(nil), w.deleted...), nil
}
func (w *fakeWorktree) tracked() ([]string, error)   { return w.listed, nil }
func (w *fakeWorktree) Files() ([]string, error)     { return w.files, nil }
func (w *fakeWorktree) SpecFiles() ([]string, error) { return w.specs, nil }

func (w *fakeWorktree) ReadWorking(rel string) ([]byte, bool) {
	text, ok := w.working[rel]
	return []byte(text), ok
}

func (w *fakeWorktree) readAt(rev, rel string) ([]byte, bool) {
	text, ok := w.atRevision[rev+":"+rel]
	return []byte(text), ok
}

func (w *fakeWorktree) trees() (trees, string) { return w.tree, w.treeProblem }
func (w *fakeWorktree) headID() (string, bool) { return w.head, w.head != "" }
func (w *fakeWorktree) headLabel() string      { return w.head }

type fakeRunner struct {
	ran                  []string
	codes                map[string]int
	prints, printsErrors map[string]string
	out, errs            io.Writer
}

func (r *fakeRunner) run(c command, _ bool) int {
	argv := strings.Join(c.Argv, " ")
	r.ran = append(r.ran, argv)
	_, _ = io.WriteString(r.out, r.prints[argv])        // WHY: メモリへの書き足しは誤りを返さない
	_, _ = io.WriteString(r.errs, r.printsErrors[argv]) // WHY: メモリへの書き足しは誤りを返さない
	return r.codes[argv]
}

func testTool(t *testing.T, wt worktree) (*tool, *fakeRunner, *bytes.Buffer) {
	t.Helper()
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	out := &bytes.Buffer{}
	runner := &fakeRunner{codes: map[string]int{}, prints: map[string]string{}, printsErrors: map[string]string{}}
	tl := &tool{
		root: "/w/theme", wt: wt, dir: t.TempDir(), now: clock.Now, start: clock.Now(),
		toolchain: func() []any { return []any{[]any{"go", "go1.21"}} }, sources: func(...string) ([]string, error) { return []string{"go.mod"}, nil },
		runCommand: runner.run, out: out, errs: out,
	}
	runner.out, runner.errs = tl.seen.tee(out, out)
	return tl, runner, out
}

func countFiles(t *testing.T, dir string) int {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return len(entries)
}

func runLines(t *testing.T, tl *tool) []string {
	t.Helper()
	lines, err := readLines(filepath.Join(tl.dir, "runs.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	return lines
}

func cmds(argv ...string) []command {
	return []command{{Cwd: ".", Argv: argv}}
}

func miniTable() table {
	return miniTableWith(miniChange{})
}

type miniChange struct {
	srcRow    []entry
	srcCanon  string
	xCanon    string
	version   string
	depAsRows bool
}

func gated(check string, patterns ...string) entry {
	return entry{Check: check, IfAny: patterns, gated: true, globs: newGlobs(patterns)}
}

func miniTableWith(change miniChange) table {
	srcEntries := change.srcRow
	if srcEntries == nil {
		srcEntries = []entry{{Check: "X"}, {Check: "Y"}, {Check: "P"}, gated("W", "src/deep/**")}
	}
	pick := func(value, fallback string) string {
		if value != "" {
			return value
		}
		return fallback
	}
	depRow := row{group: "DEP", all: true, canon: "all"}
	if change.depAsRows {
		depRow = row{group: "DEP", entries: []entry{{Check: "X"}}, canon: "r-dep"}
	}
	g := func(id, label string, versionOnly bool, patterns ...string) group {
		return group{ID: id, Label: label, Patterns: patterns, versionOnly: versionOnly, globs: newGlobs(patterns), canon: strings.ToLower(id)}
	}
	return table{
		baseDefault: "main", noRows: []string{"BALL"},
		groups: []group{g("DOC", "文書", false, "docs/**", "**/*.md"), g("SRC", "ソース", false, "src/**"), g("DEP", "依存", false, "package.json"),
			g("FX", "見本の版の行だけ", true, "fx/*.json"), g("BALL", "受け皿", false, "misc/**")},
		checks: []check{
			{ID: "X", Label: "検査X", Commands: cmds("run", "x"), canon: pick(change.xCanon, "check-x")},
			{ID: "Y", Label: "検査Y（Xに含まれる）", Commands: cmds("run", "y"), CoveredBy: "X"},
			{ID: "Z", Label: "引き金だけ", Commands: cmds("run", "z"), OnlyByTrigger: true, TriggerLabel: "Zの引き金のファイル"},
			{ID: "W", Label: "PR の前だけ", Commands: cmds("run", "w"), BeforePR: true},
			{ID: "P", Label: "Q を使う", Commands: cmds("run", "p"), Requires: "Q"},
			{ID: "Q", Label: "組み立て", Commands: cmds("run", "q")},
			{ID: "C", Label: "Chrome", Commands: cmds("run", "c"), UsesChrome: true},
		},
		rows: []row{
			{group: "DOC", entries: []entry{{Check: "X"}}, canon: "r-doc"},
			{group: "SRC", entries: srcEntries, canon: pick(change.srcCanon, "r-src")},
			depRow,
			{group: "FX", entries: []entry{{Check: "Q"}}, canon: "r-fx"},
			{group: "BALL", entries: []entry{{Check: "X"}}, canon: "r-ball"},
			{group: unmatched, all: true, canon: "all"},
		},
		triggers: []trigger{{check: "Z", patterns: []string{"**/*.go"}, globs: newGlobs([]string{"**/*.go"}), canon: "t-z"}},
		timing:   timing{fast: 5, light: 12, heavyTheme: 40, heavy: []heavyTarget{{check: "X", minutes: 5}}},
		others:   map[string]string{"version": pick(change.version, "1")},
	}
}

func t1Check() check {
	return check{ID: "T1", Label: "仕様の検査", Commands: cmds("tla")}
}

//declscope:core

package hooks

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/hooktest/hookcase"
)

const repo = "../.."

var crashTraces = []string{"panic:", "goroutine ", "Traceback", "runtime error"}

func realTemp(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestTheCasesCoverEveryHookAndEveryBrokenInput(t *testing.T) {
	cases, err := hookcase.Load(repo)
	if err != nil {
		t.Fatal(err)
	}
	judged, broken, bench := map[string]int{}, map[string]map[string]bool{}, map[string]bool{}
	for _, c := range cases {
		switch c.Group {
		case "judge":
			judged[c.Hook]++
		case "broken":
			if broken[c.Hook] == nil {
				broken[c.Hook] = map[string]bool{}
			}
			switch {
			case c.StdinRaw != nil && *c.StdinRaw == "":
				broken[c.Hook]["空"] = true
			case c.StdinRaw != nil:
				broken[c.Hook]["読めない JSON"] = true
			default:
				broken[c.Hook]["LOOP_* の欠け"] = true
			}
		default:
			t.Errorf("%s: 群 %q は judge か broken にする", c.Name, c.Group)
		}
		if c.Bench {
			bench[c.Hook] = true
		}
	}
	for _, hook := range hookcase.Hooks {
		if judged[hook] == 0 {
			t.Errorf("%s の判定の見本が無い", hook)
		}
		for _, kind := range []string{"空", "読めない JSON", "LOOP_* の欠け"} {
			if !broken[hook][kind] {
				t.Errorf("%s の壊れた入力（%s）の見本が無い", hook, kind)
			}
		}
		if !bench[hook] {
			t.Errorf("%s に計測の典型の1件（bench）が無い", hook)
		}
	}
}

func readSources(t *testing.T) {
	t.Helper()
	for _, dir := range []string{"cmd/loopctl", "internal"} {
		err := filepath.WalkDir(filepath.Join(repo, dir), func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") {
				return err
			}
			_, err = os.ReadFile(path)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestEveryCaseMatchesTheBasePythonHook(t *testing.T) {
	readSources(t)
	cases, err := hookcase.Load(repo)
	if err != nil {
		t.Fatal(err)
	}
	ref, err := hookcase.BaseRef(repo)
	if err != nil {
		t.Fatal(err)
	}
	work := realTemp(t)
	base, err := hookcase.Extract(repo, ref, filepath.Join(work, "base"), "tools/check_plan.py")
	if errors.Is(err, hookcase.ErrNoPython) {
		t.Skipf("base に Python のフックが無い。固めた期待の確かめ（TestEveryCaseMatchesTheFrozenExpectation）が代わりに見る: %v", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	loopctl, err := hookcase.BuildLoopctl(repo, work)
	if err != nil {
		t.Fatal(err)
	}
	frozen := make([]expected, len(cases))
	moved, err := loadDisposition(repo)
	if err != nil {
		t.Fatal(err)
	}
	t.Run("cases", func(t *testing.T) {
		for i, c := range cases {
			i, c := i, c
			t.Run(fmt.Sprintf("%03d", i), func(t *testing.T) {
				t.Parallel()
				tree := filepath.Join(work, "trees", fmt.Sprint(i))
				py, pyFiles, pyBefore := runCase(t, c, tree, base, hookcase.PythonArgv(base, c.Hook))
				frozen[i] = freeze(c.Name, py, pyBefore, pyFiles, tree, base)
				gone, goFiles, _ := runCase(t, c, tree, base, hookcase.GoArgv(loopctl, c.Hook))
				if kind := moved[c.Name]; kind != "" {
					if why := dispositionProblem(kind, expected{Stdout: py.Stdout}, expected{Stdout: gone.Stdout}); why != "" {
						t.Errorf("%s: %s", c.Name, why)
					}
				} else if py != gone {
					t.Errorf("%s: 判定が base の Python と違う\nPython: %+v\nGo:     %+v", c.Name, py, gone)
				}
				if !reflect.DeepEqual(pyFiles, goFiles) {
					t.Errorf("%s: 置き場に残したファイルが base の Python と違う\nPython: %v\nGo:     %v", c.Name, pyFiles, goFiles)
				}
				for _, trace := range crashTraces {
					if strings.Contains(gone.Stderr, trace) || strings.Contains(gone.Stdout, trace) {
						t.Errorf("%s: Go のフックが異常終了の跡 %q を出した: %s", c.Name, trace, gone.Stderr)
					}
				}
			})
		}
	})
	if os.Getenv("HOOK_FREEZE_WRITE") == "1" && !t.Failed() {
		if err := writeFrozen(repo, base.Commit, frozen); err != nil {
			t.Fatal(err)
		}
	}
}

func runCase(t *testing.T, c hookcase.Case, tree string, base hookcase.Base, argv []string) (hookcase.Result, map[string]string, map[string]string) {
	t.Helper()
	if err := c.Setup(tree, base); err != nil {
		t.Fatal(err)
	}
	before, err := snapshot(tree)
	if err != nil {
		t.Fatal(err)
	}
	res, err := hookcase.Run(argv, c.Input(tree), c.Environ(tree, base), tree)
	if err != nil {
		t.Fatal(err)
	}
	files, err := snapshot(tree)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(tree); err != nil {
		t.Fatal(err)
	}
	return res, files, before
}

func snapshot(tree string) (map[string]string, error) {
	files := map[string]string{}
	err := filepath.WalkDir(tree, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == ".git" || d.Name() == "__pycache__") {
			return filepath.SkipDir
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(tree, path)
		if err != nil {
			return err
		}
		if d.Type()&os.ModeSymlink != 0 {
			target, err := os.Readlink(path)
			files[filepath.ToSlash(rel)] = "-> " + target
			return err
		}
		body, err := os.ReadFile(path)
		files[filepath.ToSlash(rel)] = string(body)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("置き場を読めない: %w", err)
	}
	return files, nil
}

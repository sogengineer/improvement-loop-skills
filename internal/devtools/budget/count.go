//declscope:core

package budget

import (
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"
)

type Env struct {
	FS     fs.FS
	Table  string
	Today  time.Time
	Listed map[string]bool
}

// WHY: 数えるのは git が知っているファイルだけ（無視する組み立て物・控えを数えると手元ごとに値が変わる）。一覧が無い試験の FS は全部を数える
func (e Env) listed(p string) bool { return e.Listed == nil || e.Listed[p] }

type reading struct {
	Value  int
	Detail string
	Over   bool
}

type counter func(env Env, it Item) (reading, error)

var counters = map[string]counter{
	"values": countValues, "lines": countLines, "max_file_lines": countMaxFileLines, "files": countFiles,
	"text_lines": countTextLines, "nolint": countNolint, "quarantine": countQuarantine, "requires": countRequires,
	"matches": countMatches, "listed": countListed,
}

var skipDirs = map[string]bool{".git": true, "node_modules": true, ".bin": true, ".claude": true}

func walk(env Env, roots []string, keep func(string) bool) ([]string, error) {
	if len(roots) == 0 {
		roots = []string{"."}
	}
	var out []string
	for _, root := range roots {
		err := fs.WalkDir(env.FS, root, func(p string, d fs.DirEntry, err error) error {
			switch {
			case err != nil && p == root:
				return nil
			case err != nil:
				return err
			case d.IsDir() && p != root && skipDirs[d.Name()]:
				return fs.SkipDir
			case !d.IsDir() && env.listed(p) && keep(p):
				out = append(out, p)
			}
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("%s をたどれない: %w", root, err)
		}
	}
	sort.Strings(out)
	return out, nil
}

func inTestdata(p string) bool {
	return strings.HasPrefix(p, "testdata/") || strings.Contains(p, "/testdata/")
}

func isProductionGo(p string) bool {
	return strings.HasSuffix(p, ".go") && !strings.HasSuffix(p, "_test.go") && !inTestdata(p)
}

func matchesGlob(glob, p string) bool {
	if rest, ok := strings.CutPrefix(glob, "**/"); ok {
		hit, _ := path.Match(rest, path.Base(p)) // WHY: 誤りは glob の書き方が壊れたときだけで、そのファイルは数えない扱いになる
		return hit
	}
	hit, _ := path.Match(glob, p) // WHY: 誤りは glob の書き方が壊れたときだけで、そのファイルは数えない扱いになる
	return hit
}

func lineCount(text string) int {
	n := strings.Count(text, "\n")
	if text != "" && !strings.HasSuffix(text, "\n") {
		n++
	}
	return n
}

func read(fsys fs.FS, p string) (string, error) {
	data, err := fs.ReadFile(fsys, p)
	if err != nil {
		return "", fmt.Errorf("%s を読めない: %w", p, err)
	}
	return string(data), nil
}

func sumLines(env Env, files []string) (int, error) {
	total := 0
	for _, f := range files {
		text, err := read(env.FS, f)
		if err != nil {
			return 0, err
		}
		total += lineCount(text)
	}
	return total, nil
}

func countLines(env Env, it Item) (reading, error) {
	files, err := walk(env, it.In, isProductionGo)
	if err != nil {
		return reading{}, err
	}
	n, err := sumLines(env, files)
	return reading{Value: n, Detail: fmt.Sprintf("%d ファイル", len(files))}, err
}

func countTextLines(env Env, it Item) (reading, error) {
	files, err := walk(env, it.In, func(p string) bool {
		return !inTestdata(p) && (strings.HasSuffix(p, ".md") || strings.HasSuffix(p, ".tmpl"))
	})
	if err != nil {
		return reading{}, err
	}
	n, err := sumLines(env, files)
	return reading{Value: n, Detail: fmt.Sprintf("%d ファイル", len(files))}, err
}

func countMaxFileLines(env Env, it Item) (reading, error) {
	keep := isProductionGo
	if it.Glob != "" {
		keep = func(p string) bool { return matchesGlob(it.Glob, p) }
	}
	files, err := walk(env, it.In, keep)
	if err != nil {
		return reading{}, err
	}
	most, name := 0, ""
	for _, f := range files {
		text, err := read(env.FS, f)
		if err != nil {
			return reading{}, err
		}
		if n := lineCount(text); n > most {
			most, name = n, f
		}
	}
	return reading{Value: most, Detail: name}, nil
}

func countFiles(env Env, it Item) (reading, error) {
	files, err := walk(env, it.In, func(p string) bool { return matchesGlob(it.Glob, p) })
	return reading{Value: len(files)}, err
}

func countListed(_ Env, it Item) (reading, error) {
	return reading{Value: len(it.Rows), Detail: strings.Join(it.Rows, "・")}, nil
}

func countMatches(env Env, it Item) (reading, error) {
	re, err := regexp.Compile(it.Pattern)
	if err != nil {
		return reading{}, fmt.Errorf("行 %s の pattern を読めない: %w", it.ID, err)
	}
	files, err := walk(env, it.In, func(p string) bool { return !inTestdata(p) && p != env.Table })
	if err != nil {
		return reading{}, err
	}
	total := 0
	for _, f := range files {
		text, err := read(env.FS, f)
		if err != nil {
			return reading{}, err
		}
		if strings.Contains(text, "\x00") {
			continue
		}
		for _, line := range strings.Split(text, "\n") {
			if re.MatchString(line) {
				total++
			}
		}
	}
	return reading{Value: total}, nil
}

func countNolint(env Env, _ Item) (reading, error) {
	files, err := walk(env, nil, func(p string) bool { return strings.HasSuffix(p, ".go") && !inTestdata(p) })
	if err != nil {
		return reading{}, err
	}
	total := 0
	for _, f := range files {
		text, err := read(env.FS, f)
		if err != nil {
			return reading{}, err
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), f, text, parser.ParseComments|parser.SkipObjectResolution)
		if err != nil {
			return reading{}, fmt.Errorf("%s を読めない: %w", f, err)
		}
		for _, group := range parsed.Comments {
			for _, c := range group.List {
				if strings.HasPrefix(c.Text, "//nolint") {
					total++
				}
			}
		}
	}
	return reading{Value: total}, nil
}

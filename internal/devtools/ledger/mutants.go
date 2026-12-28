//declscope:core

package ledger

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const tailChars = 400

type testRunner interface {
	handles(path string) bool
	copied(kind string) []string
	run(run Exec, copyDir string, test, kind, records string) (int, string)
	killed(code int, output string) bool
	compile(path string) (string, error)
	forbidden() (*regexp.Regexp, string)
}

func runners() []testRunner { return []testRunner{goRunner{}} }

func runnerFor(path string) testRunner {
	for _, r := range runners() {
		if r.handles(path) {
			return r
		}
	}
	return nil
}

func loadDir(root, folder, key string, skip ...string) ([]Record, []string) {
	entries, _ := os.ReadDir(filepath.Join(root, folder)) // WHY: 読めない・無いフォルダは中身が無いものとして扱い、足りないことは別の検査（形・実在）が出す
	var items []Record
	var problems []string
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".json") || inList(skip, e.Name()) || !e.Type().IsRegular() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(root, folder, e.Name()))
		var v any
		if err == nil {
			v, err = decodeJSON(string(data))
		}
		obj, _ := v.(Record)
		l, ok := list(obj[key])
		if err != nil || !ok {
			problems = append(problems, fmt.Sprintf("%s/%s: 読めない（%v）", folder, e.Name(), err))
			continue
		}
		for _, it := range l {
			r, _ := it.(Record)
			items = append(items, r)
		}
	}
	return items, problems
}

func copyTree(root, kind string, rn testRunner, dest string, extra []string) {
	for _, rel := range rn.copied(kind) {
		copyInto(filepath.Join(root, rel), filepath.Join(dest, rel))
	}
	for _, rel := range extra {
		target := filepath.Join(dest, rel)
		if _, err := os.Lstat(target); err != nil && badRel(root, rel) == "" && isFile(filepath.Join(root, rel)) {
			copyInto(filepath.Join(root, rel), target)
		}
	}
}

var skipCopy = map[string]bool{"__pycache__": true, "node_modules": true, ".git": true, ".bin": true}

func copyInto(src, dst string) {
	_ = filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error { // WHY: 写せないファイルは飛ばし、その結果は写しの上でのテストの失敗として現れる
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(src, p) // WHY: src の下の p なので相対にできる
		if d.IsDir() && skipCopy[d.Name()] {
			return filepath.SkipDir
		}
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		if data, err := os.ReadFile(p); err == nil {
			_ = os.MkdirAll(filepath.Dir(filepath.Join(dst, rel)), 0o755) // WHY: 作れなければ次の書き込みが失敗して写しの欠けとして現れる
			_ = os.WriteFile(filepath.Join(dst, rel), data, 0o644)        // WHY: 書けなければ写しの欠けになり、写しの上のテストの失敗として現れる
		}
		return nil
	})
}

func neededFiles(r Record, mutants []Record) []string {
	files, _ := strList(r["guards"])
	if t, ok := str(r["test"]); ok {
		files = append(files, strings.Split(t, "::")[0])
	}
	for _, m := range mutants {
		if f, ok := str(m["file"]); ok {
			files = append(files, f)
		}
	}
	return files
}

func mutantProblems(r, m Record, root string) []string {
	label := pyText(m["id"])
	target, ok1 := str(m["file"])
	find, ok2 := str(m["find"])
	replace, ok3 := str(m["replace"])
	if !ok1 || !ok2 || !ok3 || find == "" {
		return []string{label + ": file・find・replace は文字列にする（find は空にしない）"}
	}
	if badRel(root, target) != "" {
		return []string{label + ": file はリポジトリの中の相対パスだけ（絶対パス・`..`・外へ出るシンボリックリンクは断る）"}
	}
	if guards, _ := strList(r["guards"]); !inList(guards, target) {
		return []string{fmt.Sprintf("%s: %s が guards のファイルでない（変異は guards のファイルだけを変える）", label, target)}
	}
	if rn := runnerFor(target); rn != nil {
		if re, words := rn.forbidden(); re.MatchString(replace) {
			return []string{fmt.Sprintf("%s: replace に %s を含めない（落とすのでなく、直しを戻す形にする）", label, words)}
		}
	}
	body, ok := readText(root, target)
	if !ok {
		return []string{fmt.Sprintf("%s: %s を読めない", label, target)}
	}
	if n := strings.Count(body, find); n != 1 {
		return []string{fmt.Sprintf("%s: find が %s に %d 回当たる（ちょうど1回にする。組み直しで当て先が外れた）", label, target, n)}
	}
	return nil
}

func tailOf(s string) string {
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > tailChars {
		return string(r[len(r)-tailChars:])
	}
	return s
}

// WHY: 作れないまま空の名前で進むと、写しと変異が作業ディレクトリの本物のファイルへ書かれる
func tempDirs(prefix string) (string, string, func(), error) {
	tmp, err := os.MkdirTemp("", prefix)
	if err != nil {
		return "", "", nil, fmt.Errorf("一時のフォルダを作れない（%w）", err)
	}
	records, err := os.MkdirTemp("", "records-")
	if err != nil {
		removeAll(tmp)
		return "", "", nil, fmt.Errorf("一時のフォルダを作れない（%w）", err)
	}
	return tmp, records, func() { removeAll(tmp); removeAll(records) }, nil
}

func runMutant(run Exec, r, m Record, root string, extra []string) string {
	test, _ := str(r["test"])
	rn := runnerFor(strings.Split(test, "::")[0])
	kind := pyText(r["kind"])
	tmp, records, cleanup, err := tempDirs("mutant-")
	if err != nil {
		return err.Error()
	}
	defer cleanup()
	copyTree(root, kind, rn, tmp, extra)
	file := pyText(m["file"])
	path := filepath.Join(tmp, file)
	if !inside(tmp, file) {
		return fmt.Sprintf("変異の書き込み先が一時の写しの外になる（%s）。書かずに止めた", file)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Sprintf("変異を当てる %s を写しに読めない", file)
	}
	mutated := strings.Replace(string(data), pyText(m["find"]), pyText(m["replace"]), 1)
	if err := os.WriteFile(path, []byte(mutated), 0o644); err != nil {
		return fmt.Sprintf("変異を書けない（%s）", err)
	}
	if cr := runnerFor(file); cr != nil {
		if what, err := cr.compile(path); err != nil {
			return fmt.Sprintf("変異を当てた %s が %s を通らない（%s）", file, what, tailOf(err.Error()))
		}
	}
	code, out := rn.run(run, tmp, test, kind, records)
	switch {
	case code == 0:
		return "生き残った（変異を当てても性質のテストが通る）"
	case !rn.killed(code, out):
		return "assert の失敗でなく誤りで落ちた（数えない）:\n" + tailOf(out)
	}
	return ""
}

func baselineProblem(run Exec, r Record, root string, extra []string) string {
	test, _ := str(r["test"])
	rn := runnerFor(strings.Split(test, "::")[0])
	tmp, records, cleanup, err := tempDirs("baseline-")
	if err != nil {
		return err.Error()
	}
	defer cleanup()
	copyTree(root, pyText(r["kind"]), rn, tmp, extra)
	if code, out := rn.run(run, tmp, test, pyText(r["kind"]), records); code != 0 {
		return "変異を当てる前の写しで、性質のテストが通らない:\n" + tailOf(out)
	}
	return ""
}

func ledgerOf(root string) map[string]string {
	owner := map[string]string{}
	names, files := headFiles(root)
	for _, name := range names {
		if name == retiredRel {
			continue
		}
		if rows, _, problems := parseLedger([]string{name}, files); len(problems) == 0 {
			for _, r := range rows {
				owner[pyText(r.rec["id"])] = name
			}
		}
	}
	return owner
}

func RunAll(w io.Writer, run Exec, root, only string, ledgers []string) []string {
	rows, problems := loadDir(root, ledgerDir, "properties", retiredRel)
	mutants, more := loadDir(root, mutantDir, "mutants")
	problems = append(problems, more...)
	known := map[string]bool{}
	for _, r := range rows {
		known[pyText(r["id"])] = true
	}
	for _, m := range mutants {
		if !known[pyText(m["id"])] {
			problems = append(problems, pyText(m["id"])+": 台帳に無い記号の変異")
		}
	}
	owner := ledgerOf(root)
	for _, name := range ledgers {
		found := false
		for _, o := range owner {
			found = found || o == name
		}
		if !found {
			problems = append(problems, name+": 指定の台帳が無い・読めない")
		}
	}
	for _, r := range rows {
		id := pyText(r["id"])
		if kind, _ := str(r["kind"]); (kind != "core" && kind != "root") || (only != "" && id != only) || (len(ledgers) > 0 && !inList(ledgers, owner[id])) {
			continue
		}
		problems = append(problems, runRow(w, run, root, r, mutants)...)
	}
	return problems
}

func runRow(w io.Writer, run Exec, root string, r Record, all []Record) []string {
	id := pyText(r["id"])
	var mine []Record
	for _, m := range all {
		if pyText(m["id"]) == id {
			mine = append(mine, m)
		}
	}
	if len(mine) == 0 {
		return []string{id + ": 変異が無い（mutants/ に直しを戻す形の変異を1つ以上置く）"}
	}
	var problems []string
	for _, m := range mine {
		problems = append(problems, mutantProblems(r, m, root)...)
	}
	test, _ := str(r["test"])
	if len(problems) > 0 || runnerFor(strings.Split(test, "::")[0]) == nil {
		return problems
	}
	if broken := baselineProblem(run, r, root, neededFiles(r, mine)); broken != "" {
		return []string{id + ": " + broken}
	}
	for i, m := range mine {
		reason := runMutant(run, r, m, root, neededFiles(r, mine))
		shown := "落ちた（合格）"
		if reason != "" {
			shown = strings.SplitN(reason, "\n", 2)[0]
			problems = append(problems, fmt.Sprintf("%s 変異%d: %s", id, i+1, reason))
		}
		_, _ = fmt.Fprintf(w, "%s 変異%d: %s\n", id, i+1, shown) // WHY: 進みの表示で、書けなくても判定には響かない
	}
	return problems
}

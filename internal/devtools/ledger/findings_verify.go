//declscope:core

// WHY: ループの直しが守りの登録を変えると自分で判定を弱められるので、守りを回す前に断る
package ledger

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var (
	bodyIDHead = regexp.MustCompile(`^F(?:-[A-Z0-9]+)+`)
	bodyPath   = regexp.MustCompile("`([^`\\s]+)`")
	restNoise  = regexp.MustCompile(`[\s:：\-・、。]|なし`)
)

type Request struct {
	Base       string
	Claimed    []string
	CheckClaim bool
	Only       map[string]bool
	Unloadable []string
	Agent      bool
	Known      string
}

func indentOf(line string) int { return len(line) - len(strings.TrimLeft(line, " \t")) }

func bodyBlock(body, label, code string) ([]string, []string) {
	lines := strings.Split(body, "\n")
	var starts []int
	for i, l := range lines {
		if strings.Contains(l, label) {
			starts = append(starts, i)
		}
	}
	if len(starts) > 1 {
		return nil, []string{fmt.Sprintf("%s 本文に「%s」が %d か所ある（1か所にする）", code, label, len(starts))}
	}
	if len(starts) == 0 {
		return []string{}, nil
	}
	at := starts[0]
	block := []string{strings.SplitN(lines[at], label, 2)[1]}
	for _, l := range lines[at+1:] {
		if strings.TrimSpace(l) == "" || indentOf(l) <= indentOf(lines[at]) {
			break
		}
		block = append(block, l)
	}
	return block, nil
}

func isIDChar(b byte) bool {
	return b == '-' || (b >= '0' && b <= '9') || (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z')
}

func idsIn(line string) []string {
	var out []string
	for i := 0; i < len(line); i++ {
		if line[i] != 'F' || (i > 0 && isIDChar(line[i-1])) {
			continue
		}
		m := bodyIDHead.FindString(line[i:])
		if m != "" && (i+len(m) == len(line) || !isIDChar(line[i+len(m)])) {
			out = append(out, m)
			i += len(m) - 1
		}
	}
	return out
}

func BodyIDs(body string) ([]string, []string) {
	block, problems := bodyBlock(body, bodyLabel, "FL3")
	if block == nil {
		return nil, problems
	}
	seen := map[string]bool{}
	var ids []string
	for _, line := range block {
		if at := strings.IndexAny(line, "（("); at >= 0 {
			line = line[:at]
		}
		for _, id := range idsIn(line) {
			if !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
	}
	sort.Strings(ids)
	return ids, nil
}

func BodyUnloadable(body string) ([]string, []string) {
	block, problems := bodyBlock(body, unloadableLabel, "FL8")
	if block == nil {
		return nil, problems
	}
	var paths []string
	for _, line := range block {
		for _, m := range bodyPath.FindAllStringSubmatch(line, -1) {
			paths = append(paths, placePath(m[1]))
		}
	}
	if rest := restNoise.ReplaceAllString(strings.Join(block, ""), ""); rest != "" && len(paths) == 0 {
		return nil, []string{fmt.Sprintf("FL8 本文の「%s」に、直した場所を `パス` の形で書く（無ければ なし）", unloadableLabel)}
	}
	return paths, nil
}

func findingFiles(root string) map[string]string {
	found := map[string]string{}
	for _, rel := range []string{kindsFile, checksFile} {
		if body, ok := readText(root, rel); ok {
			found[rel] = body
		}
	}
	entries, _ := os.ReadDir(filepath.Join(root, entriesDir)) // WHY: 読めない・無いフォルダは中身が無いものとして扱い、足りないことは別の検査（形・実在）が出す
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".json") && e.Type().IsRegular() {
			found[entriesDir+"/"+e.Name()], _ = readText(root, entriesDir+"/"+e.Name())
		}
	}
	return found
}

func baseFindingFiles(g Git, mb string) (map[string]string, []string) {
	code, out := g.Run("ls-tree", "-r", "-z", "--name-only", mb, "--", findingsDir+"/")
	if code != 0 {
		return nil, []string{"base の台帳の一覧を取れない（git ls-tree が失敗）"}
	}
	found := map[string]string{}
	var problems []string
	for _, rel := range strings.Split(out, "\x00") {
		nested := strings.Contains(strings.TrimPrefix(rel, entriesDir+"/"), "/")
		wanted := rel == kindsFile || rel == checksFile || (strings.HasPrefix(rel, entriesDir+"/") && strings.HasSuffix(rel, ".json") && !nested)
		if rel == "" || !wanted {
			continue
		}
		if c, body := g.Run("show", mb+":"+rel); c == 0 {
			found[rel] = body
		} else {
			problems = append(problems, fmt.Sprintf("base の %s を取り出せない（git show が失敗）", rel))
		}
	}
	return found, problems
}

func mergeBaseFiles(g Git, ref string) (string, map[string]string, []string) {
	mb, ok := g.mergeBase(ref)
	if !ok {
		return "", nil, []string{fmt.Sprintf("FL0 base を取れない（git merge-base HEAD %s）", ref)}
	}
	files, fetch := baseFindingFiles(g, mb)
	return mb, files, fetch
}

func absorb(into *Ledger, other Ledger) {
	for _, id := range other.kindOrder {
		if _, ok := into.kinds[id]; !ok {
			into.kinds[id] = other.kinds[id]
			into.kindOrder = append(into.kindOrder, id)
		}
	}
	for _, id := range other.checkOrder {
		if _, ok := into.checks[id]; !ok {
			into.checks[id] = other.checks[id]
			into.checkOrder = append(into.checkOrder, id)
		}
	}
	seen := map[string]bool{}
	for _, e := range into.entries {
		seen[pyText(e["id"])] = true
	}
	for _, e := range other.entries {
		if !seen[pyText(e["id"])] {
			into.entries = append(into.entries, e)
		}
	}
	into.problems = append(into.problems, other.problems...)
	into.present = into.present || other.present
}

func humanFileProblems(head map[string]string, bases []map[string]string) []string {
	var out []string
	for _, rel := range []string{kindsFile, checksFile} {
		differs := true
		for _, b := range bases {
			bv, bok := b[rel]
			hv, hok := head[rel]
			differs = differs && (bok != hok || bv != hv)
		}
		if differs {
			out = append(out, fmt.Sprintf("FL9 %s は人だけが変える（種類の一覧と lint・不変条件の登録は人が見る）。ループの直しでは変えない", rel))
		}
	}
	return out
}

func changedPaths(g Git, mb string) (map[string]bool, bool) {
	code, diff := g.Run("diff", "--name-only", "--no-renames", "-z", mb)
	code2, fresh := g.Run("ls-files", "--others", "--exclude-standard", "-z")
	if code != 0 || code2 != 0 {
		return nil, false
	}
	out := map[string]bool{}
	for _, p := range strings.Split(diff+"\x00"+fresh, "\x00") {
		if p != "" {
			out[p] = true
		}
	}
	return out, true
}

func unloadableProblems(paths []string, r Runner, changed map[string]bool, known bool) []string {
	if !known {
		return []string{"FL8 守りを載せられないと挙げた場所を確かめられない（差分を読めない）"}
	}
	var out []string
	for _, p := range paths {
		switch {
		case r.Unloadable(p) == "":
			out = append(out, fmt.Sprintf("FL8 %s は守りを載せられる場所（変異の写しに入る）。台帳に項目を足して守りを載せる", p))
		case !changed[p]:
			out = append(out, fmt.Sprintf("FL8 %s はこの差分で変えていない（守りを載せられない場所として挙げるのは、直した場所だけ）", p))
		}
	}
	return out
}

func VerifyFindings(root string, req Request, r Runner, run Exec) []string {
	g := Git{Root: root}
	mb, oldFiles, fetch := mergeBaseFiles(g, req.Base)
	if mb == "" {
		return fetch
	}
	raw := findingFiles(root)
	head := parseFindings(raw)
	old := parseFindings(oldFiles)
	old.problems = append(append([]string{}, fetch...), old.problems...)
	bases := []map[string]string{oldFiles}
	if req.Known != "" {
		kmb, kfiles, kfetch := mergeBaseFiles(g, req.Known)
		if kmb == "" {
			return kfetch
		}
		known := parseFindings(kfiles)
		known.problems = append(append([]string{}, kfetch...), known.problems...)
		absorb(&old, known)
		bases = append(bases, kfiles)
	}
	if req.Agent {
		if stop := humanFileProblems(raw, bases); len(stop) > 0 {
			return stop
		}
	}
	if r == nil {
		r = repoRunner{root: root, checks: head.checks, run: run}
	}
	problems := judge(old, head, req.Claimed, req.CheckClaim, r, req.Only)
	if len(req.Unloadable) > 0 {
		changed, ok := changedPaths(g, mb)
		problems = append(problems, unloadableProblems(req.Unloadable, r, changed, ok)...)
	}
	return problems
}

//declscope:core

package ledger

import (
	"fmt"
	"strings"
)

type testRef struct {
	path, class, name string
}

type testLang interface {
	handles(path string) bool
	check(label string, ref testRef, source string) (problems []string, readable bool)
	rebinding(oldSource, newSource string) []string
}

func parseRef(test string) testRef {
	parts := append(strings.Split(test, "::"), "", "", "")
	if strings.HasSuffix(parts[0], ".go") {
		return testRef{path: parts[0], name: parts[1]}
	}
	return testRef{path: parts[0], class: parts[1], name: parts[2]}
}

func langFor(path string) testLang {
	for _, l := range languages() {
		if l.handles(path) {
			return l
		}
	}
	return nil
}

func g3Tests(rows []row, root string, g Git, mb string) []string {
	var problems []string
	for _, r := range rows {
		test, ok := str(r.rec["test"])
		if kind, _ := str(r.rec["kind"]); (kind != "core" && kind != "root") || !ok {
			continue
		}
		ref := parseRef(test)
		source, found := readText(root, ref.path)
		lang := langFor(ref.path)
		if !found || lang == nil {
			continue
		}
		label := pyText(r.rec["id"])
		found1, readable := lang.check(label, ref, source)
		problems = append(problems, found1...)
		if readable && mb != "" {
			problems = append(problems, baseRebinding(g, mb, label, ref.path, source, lang)...)
		}
	}
	return problems
}

func baseRebinding(g Git, mb, label, path, source string, lang testLang) []string {
	old, present, found := g.showBase(mb, path)
	if !present {
		out := make([]string, 0, len(found))
		for _, p := range found {
			out = append(out, strings.Replace(p, "G2", "G3 "+label, 1))
		}
		return out
	}
	var out []string
	for _, p := range lang.rebinding(old, source) {
		out = append(out, fmt.Sprintf("G3 %s: %s が%s", label, path, p))
	}
	return out
}

func skipMessage(label string, found []string) string {
	return fmt.Sprintf("G3 %s: skip・expectedFailure が入っている（%s）", label, strings.Join(found, "・"))
}

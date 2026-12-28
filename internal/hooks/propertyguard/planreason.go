//declscope:core

package propertyguard

import (
	"fmt"
	"os"
	"slices"
	"sort"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/devtools/checkplan"
	"github.com/sogengineer/improvement-loop-skills/internal/hooks/hookio"
)

var ledgerSelf = []string{"tools/property_ledger.py", "tools/property_mutants.py", "internal/devtools/ledger/main.go"}

func planReason(oldText string, hasOld bool, text, absolute string) (string, error) {
	newPlan, ok := hookio.Load([]byte(text))
	if !ok {
		return "検査の表が JSON として読めなくなる変更は断る", nil
	}
	if !hasOld {
		return "", nil
	}
	oldPlan, ok := hookio.Load([]byte(oldText))
	if !ok {
		return "今の検査の表が読めないので断る", nil
	}
	before, err := required(oldPlan)
	if err != nil {
		return "", err
	}
	after, err := required(newPlan)
	if err != nil {
		return "", err
	}
	if planChangesRequired(before, after) {
		return "U1・U2・M1 の検査のコマンドと、それを回す組の項目は変えられない（人だけが変える）", nil
	}
	root, hasRoot, err := repoRoot(absolute)
	if err != nil || !hasRoot {
		return "", err
	}
	for _, path := range m1Files(root) {
		chosen, err := checkplan.Selected([]byte(text), []string{path})
		if err != nil {
			return "検査の表から PR の前の選択を計算できない変更は断る", nil
		}
		if !slices.Contains(chosen, "M1") {
			return fmt.Sprintf("組の globs の変更で %s が M1（変異）を回す組から外れる変更は断る", path), nil
		}
	}
	return "", nil
}

// WHY: 読めない記載は、その記載だけ飛ばす。台帳の形の誤りは台帳の検査が落とす
func m1Files(root string) []string {
	files := map[string]bool{}
	for _, f := range ledgerSelf {
		if hookio.IsFile(hookio.Join(root, f)) || !strings.HasSuffix(f, ".go") {
			files[f] = true
		}
	}
	for _, folder := range []string{ledgerPrefix + "mutants/", ledgerPrefix} {
		entries, _ := os.ReadDir(hookio.Join(root, folder)) // WHY: 無い・読めないフォルダは記載が無いものとして扱う
		for _, e := range entries {
			if !strings.HasSuffix(e.Name(), ".json") {
				continue
			}
			files[folder+e.Name()] = true
			text, err := os.ReadFile(hookio.Join(root, folder, e.Name()))
			if err != nil {
				continue
			}
			doc, _ := hookio.Load(text)
			top, _ := doc.(map[string]any)
			for _, item := range asList(top["mutants"]) {
				file, _ := asMap(item)["file"].(string)
				files[file] = file != ""
			}
			for _, item := range asList(top["properties"]) {
				record := asMap(item)
				if kind, _ := record["kind"].(string); kind == "core" || kind == "root" {
					test, _ := record["test"].(string)
					files[strings.SplitN(test, "::", 2)[0]] = true
					for _, g := range asList(record["guards"]) {
						name, _ := g.(string)
						files[name] = name != ""
					}
				}
			}
		}
	}
	var out []string
	for f, keep := range files {
		if keep {
			out = append(out, f)
		}
	}
	sort.Strings(out)
	return out
}

func asList(v any) []any {
	list, _ := v.([]any)
	return list
}

func asMap(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

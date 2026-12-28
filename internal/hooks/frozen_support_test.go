//declscope:core

package hooks

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/hooktest/hookcase"
)

const (
	frozenFile    = "testdata/hooks/expected.json"
	frozenBaseDir = "testdata/hooks/base"
	treeMark      = "{tree}"
	pluginMark    = "{plugin}"
	baseMark      = "{base}"
)

type expected struct {
	Name    string            `json:"name"`
	Code    int               `json:"code"`
	Stdout  string            `json:"stdout"`
	Stderr  string            `json:"stderr"`
	Files   map[string]string `json:"files"`
	Removed []string          `json:"removed"`
}

type frozen struct {
	Version    int        `json:"version"`
	BaseCommit string     `json:"base_commit"`
	Results    []expected `json:"results"`
}

type disposition struct {
	Moved   struct{ Cases []string } `json:"moved"`
	Retired struct{ Cases []string } `json:"retired"`
}

func loadDisposition(repo string) (map[string]string, error) {
	data, err := os.ReadFile(filepath.Join(repo, "testdata/hooks/python_guard_disposition.json"))
	if err != nil {
		return nil, fmt.Errorf("移した・引退の表を読めない: %w", err)
	}
	var d disposition
	if err := json.Unmarshal(data, &d); err != nil {
		return nil, fmt.Errorf("移した・引退の表が JSON として読めない: %w", err)
	}
	out := map[string]string{}
	for _, name := range d.Moved.Cases {
		out[name] = "moved"
	}
	for _, name := range d.Retired.Cases {
		out[name] = "retired"
	}
	return out, nil
}

func denies(stdout string) bool { return strings.Contains(stdout, `"permissionDecision": "deny"`) }

// WHY: Python が断る形を Go が許す食い違いを表で通すと、守りが弱まったことに試験が気づかない
func dispositionProblem(kind string, want, got expected) string {
	switch {
	case kind == "moved" && denies(want.Stdout) && denies(got.Stdout):
		return ""
	case kind == "retired" && !denies(want.Stdout) && denies(got.Stdout):
		return ""
	}
	return fmt.Sprintf("表の種類 %s と判定が合わない（Python が断る=%v、Go が断る=%v）", kind, denies(want.Stdout), denies(got.Stdout))
}

func frozenBase(repo string) hookcase.Base {
	return hookcase.Base{Dir: filepath.Join(repo, filepath.FromSlash(frozenBaseDir)), Commit: "frozen", Suffix: ".txt"}
}

func normalize(text string, tree string, base hookcase.Base) string {
	text = strings.ReplaceAll(text, base.PluginRoot(), pluginMark)
	text = strings.ReplaceAll(text, base.Dir, baseMark)
	return strings.ReplaceAll(text, tree, treeMark)
}

func freeze(name string, res hookcase.Result, before, after map[string]string, tree string, base hookcase.Base) expected {
	kept := map[string]string{}
	removed := []string{}
	for rel, body := range after {
		if old, had := before[rel]; !had || old != body {
			kept[rel] = normalize(body, tree, base)
		}
	}
	for rel := range before {
		if _, still := after[rel]; !still {
			removed = append(removed, rel)
		}
	}
	sort.Strings(removed)
	return expected{Name: name, Code: res.Code, Stdout: normalize(res.Stdout, tree, base), Stderr: normalize(res.Stderr, tree, base), Files: kept, Removed: removed}
}

func writeFrozen(repo, commit string, results []expected) error {
	data, err := json.MarshalIndent(frozen{Version: 1, BaseCommit: commit, Results: results}, "", " ")
	if err != nil {
		return fmt.Errorf("期待を JSON にできない: %w", err)
	}
	if err := os.WriteFile(filepath.Join(repo, filepath.FromSlash(frozenFile)), append(data, '\n'), 0o644); err != nil {
		return fmt.Errorf("期待を書けない: %w", err)
	}
	return nil
}

func loadFrozen(repo string) ([]expected, error) {
	data, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(frozenFile)))
	if err != nil {
		return nil, fmt.Errorf("固めた期待を読めない: %w", err)
	}
	var f frozen
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("固めた期待が JSON として読めない: %w", err)
	}
	return f.Results, nil
}

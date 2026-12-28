package archrule

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const (
	moduleDepguardFile = ".golangci.yml"
	moduleAllowPath    = "linters.settings.depguard.rules.main.allow"
)

//declscope:shared
const moduleRoot = "../.."

var moduleLine = regexp.MustCompile(`(?m)^module\s+(\S+)\s*$`)

//declscope:shared
func modulePath(root string) (string, error) {
	data, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		return "", fmt.Errorf("go.mod を読めない: %w", err)
	}
	m := moduleLine.FindSubmatch(data)
	if m == nil {
		return "", fmt.Errorf("go.mod に module の行が無い")
	}
	return string(m[1]), nil
}

// WHY: ここに一覧を写すと depguard の設定とずれるので、設定の main の allow を読む
func moduleAllowList(root string) ([]string, error) {
	data, err := os.ReadFile(filepath.Join(root, moduleDepguardFile))
	if err != nil {
		return nil, fmt.Errorf("%s を読めない: %w", moduleDepguardFile, err)
	}
	var path []string
	var indents []int
	var allow []string
	inAllow := -1
	for _, raw := range strings.Split(string(data), "\n") {
		text := strings.TrimSpace(raw)
		if text == "" || strings.HasPrefix(text, "#") {
			continue
		}
		indent := len(raw) - len(strings.TrimLeft(raw, " "))
		if inAllow >= 0 {
			if indent > inAllow && strings.HasPrefix(text, "- ") {
				allow = append(allow, strings.Trim(strings.TrimSpace(strings.TrimPrefix(text, "- ")), `"'`))
				continue
			}
			break
		}
		for len(indents) > 0 && indents[len(indents)-1] >= indent {
			path, indents = path[:len(path)-1], indents[:len(indents)-1]
		}
		key, _, found := strings.Cut(text, ":")
		if !found || strings.HasPrefix(text, "- ") {
			continue
		}
		path, indents = append(path, key), append(indents, indent)
		if strings.Join(path, ".") == moduleAllowPath {
			inAllow = indent
		}
	}
	if len(allow) == 0 {
		return nil, fmt.Errorf("%s に %s の一覧が無い", moduleDepguardFile, moduleAllowPath)
	}
	return allow, nil
}

// WHY: go.mod の require はモジュールの名で、一覧はパッケージの名。一覧のどれかのパッケージがそのモジュールの中にあれば、そのモジュールを置いてよい
func moduleAllowsModule(allow []string, module string) bool {
	for _, p := range allow {
		name := strings.TrimSuffix(strings.TrimSuffix(p, "$"), "/")
		if p != "$gostd" && (name == module || strings.HasPrefix(name, module+"/")) {
			return true
		}
	}
	return false
}

type moduleRequire struct {
	path     string
	indirect bool
}

var moduleReplaceLine = regexp.MustCompile(`(?m)^\s*replace\b`)

func moduleRequires(gomod string) ([]moduleRequire, error) {
	if m := moduleReplaceLine.FindString(gomod); m != "" {
		return nil, fmt.Errorf("go.mod に %q がある。依存は一覧の版をそのまま使う", strings.TrimSpace(m))
	}
	var out []moduleRequire
	block := false
	for _, raw := range strings.Split(gomod, "\n") {
		text := strings.TrimSpace(raw)
		switch {
		case text == "require (":
			block = true
			continue
		case block && text == ")":
			block = false
			continue
		case strings.HasPrefix(text, "require "):
			text = strings.TrimPrefix(text, "require ")
		case !block:
			continue
		}
		fields := strings.Fields(text)
		if len(fields) >= 2 {
			out = append(out, moduleRequire{path: fields[0], indirect: strings.Contains(text, "// indirect")})
		}
	}
	return out, nil
}

// WHY: indirect は一覧の物が連れてくる依存なので見ない。import の可否は dep-allowlist と depguard が止める
func moduleRequireProblems(allow []string, gomod string) []string {
	requires, err := moduleRequires(gomod)
	if err != nil {
		return []string{err.Error()}
	}
	var problems []string
	for _, r := range requires {
		if !r.indirect && !moduleAllowsModule(allow, r.path) {
			problems = append(problems, fmt.Sprintf("go.mod の require %s は %s の %s に無い", r.path, moduleDepguardFile, moduleAllowPath))
		}
	}
	return problems
}

func moduleAllow(t *testing.T) []string {
	t.Helper()
	allow, err := moduleAllowList(moduleRoot)
	if err != nil {
		t.Fatal(err)
	}
	return allow
}

func TestGoModRequiresOnlyTheDepguardAllowList(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(moduleRoot, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range moduleRequireProblems(moduleAllow(t), string(data)) {
		t.Error(p)
	}
}

func TestTheRequireCheckRefusesWhatTheListLacks(t *testing.T) {
	allow := moduleAllow(t)
	cases := []struct {
		name  string
		gomod string
		bad   bool
	}{
		{"一覧の物", "module m\n\nrequire (\n\tpgregory.net/rapid v1.1.0\n\tgolang.org/x/sync v0.10.0\n)\n", false},
		{"一覧の物が連れてくる indirect", "module m\n\nrequire github.com/davecgh/go-spew v1.1.1 // indirect\n", false},
		{"一覧に無い直の require", "module m\n\nrequire github.com/pkg/errors v0.9.1\n", true},
		{"ブロックの中の一覧に無い物", "module m\n\nrequire (\n\tpgregory.net/rapid v1.1.0\n\tgithub.com/stretchr/objx v0.5.0\n)\n", true},
		{"名前の前だけが一致する物", "module m\n\nrequire golang.org/x/syncx v0.1.0\n", true},
		{"replace", "module m\n\nreplace pgregory.net/rapid => ../rapid\n", true},
	}
	for _, c := range cases {
		if got := len(moduleRequireProblems(allow, c.gomod)) > 0; got != c.bad {
			t.Errorf("%s: 断るか %v（期待 %v）", c.name, got, c.bad)
		}
	}
}

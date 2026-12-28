package main

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestDepguardListIsReadFromTheRepositoryConfig(t *testing.T) {
	rules, err := loadDepguardAllow(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	deps := rules[depguardMain]
	for _, want := range []string{depguardGostd, "golang.org/x/sync/", "github.com/stretchr/testify/assert$"} {
		if !inSet(deps, want) {
			t.Errorf("許す一覧に %s が無い: %v", want, deps)
		}
	}
	for _, path := range []string{"golang.org/x/sync/errgroup", "github.com/stretchr/testify/assert", "strings"} {
		if !depguardAllows(deps, path) {
			t.Errorf("%s は通るはず", path)
		}
	}
	for _, path := range []string{"golang.org/x/sysx", "github.com/stretchr/testify/assertion", "github.com/stretchr/testify/mock", "pgregory.net/rapidx"} {
		if depguardAllows(deps, path) {
			t.Errorf("%s は隣の名前なので通してはいけない", path)
		}
	}
}

func TestDepguardDesktopListIsTheMainListPlusTheWindowLibraries(t *testing.T) {
	rules, err := loadDepguardAllow(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	want := append(append([]string{}, rules[depguardMain]...),
		"github.com/wailsapp/wails/v3/", "github.com/ebitengine/purego$", "github.com/ebitengine/purego/objc$")
	if !reflect.DeepEqual(rules[depguardDesktop], want) {
		t.Fatalf("desktop の一覧は main に窓のライブラリを足した物にする: %v", rules[depguardDesktop])
	}
	for _, path := range []string{"github.com/wailsapp/wails/v3/pkg/application", "github.com/ebitengine/purego", "github.com/ebitengine/purego/objc"} {
		if depguardAllows(rules[depguardMain], path) {
			t.Errorf("本体で %s が通る", path)
		}
	}
}

//declscope:shared
const depguardLedgerPrefix = "golangci/"

//declscope:shared
func depguardDenyRules(text string) []string {
	type key struct {
		name   string
		indent int
	}
	var path []key
	var out []string
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		indent := depguardIndent(line)
		for len(path) > 0 && path[len(path)-1].indent >= indent {
			path = path[:len(path)-1]
		}
		names := make([]string, len(path))
		for i, k := range path {
			names[i] = k.name
		}
		joined, item := strings.Join(names, "/"), strings.TrimSpace(strings.TrimPrefix(trimmed, "-"))
		switch {
		case strings.HasPrefix(item, "pkg:") && len(names) == 6 && joined == "linters/settings/depguard/rules/"+names[4]+"/deny":
			out = append(out, depguardLedgerPrefix+"depguard/"+names[4]+"/"+depguardItem(strings.TrimPrefix(item, "pkg:")))
		case strings.HasPrefix(item, "pattern:") && joined == "linters/settings/forbidigo/forbid":
			out = append(out, depguardLedgerPrefix+"forbidigo/"+depguardItem(strings.TrimPrefix(item, "pattern:")))
		case strings.HasSuffix(trimmed, ":") && !strings.HasPrefix(trimmed, "-"):
			path = append(path, key{strings.TrimSuffix(trimmed, ":"), indent})
		}
	}
	return out
}

func TestGolangciDenyRulesAreListedByTheirLedgerNames(t *testing.T) {
	text := `linters:
  settings:
    forbidigo:
      forbid:
        - pattern: ^time\.Sleep$
          msg: 待ちは時計の口
        - pattern: "^panic$"
          msg: panic は使わない
    depguard:
      rules:
        main:
          list-mode: strict
          allow:
            - $gostd
        domain:
          files: ["**/domain/**"]
          deny:
            - pkg: os
              desc: domain は外と通信しない
            - pkg: net # WHY: 説明
        hooks:
          deny:
            - pkg: os/exec
    revive:
      rules:
        - name: argument-limit
`
	want := []string{"golangci/forbidigo/^time\\.Sleep$", "golangci/forbidigo/^panic$", "golangci/depguard/domain/os", "golangci/depguard/domain/net", "golangci/depguard/hooks/os/exec"}
	if got := depguardDenyRules(text); !reflect.DeepEqual(got, want) {
		t.Fatalf("並べた名 %q（期待 %q）", got, want)
	}
}

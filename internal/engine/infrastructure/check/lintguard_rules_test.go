//declscope:core

package check

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
)

func TestAFailureCountsForTheRuleOnlyWhenItsNameIsInTheOutput(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		code := rapid.IntRange(1, 255).Draw(rt, "終了コード")
		mark := rapid.SampledFrom([]string{"", "no-bad", "local/no-floating"}).Draw(rt, "規則")
		out := rapid.SampledFrom([]string{"", "a.go:3 no-bad: 壊れる", "local/no-floating at b.ts", "syntax error"}).Draw(rt, "出力")
		if err := guardFailed(code, out, mark, nil); (err == nil) != strings.Contains(out, mark) {
			rt.Fatalf("規則 %q 出力 %q で %v", mark, out, err)
		}
	})
}

func TestABeforeFailureCountsOnlyWhenTheRuleNamesTheRevertedCode(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		all := []string{"a.go", "src/b.ts", "c.py"}
		from := rapid.IntRange(0, len(all)-1).Draw(rt, "戻ったコードの始め")
		code := all[from:rapid.IntRange(from+1, len(all)).Draw(rt, "戻ったコードの終わり")]
		mark := rapid.SampledFrom([]string{"no-bad", "local/no-floating"}).Draw(rt, "規則")
		out := rapid.SampledFrom([]string{"", "a.go:3 no-bad: 壊れる", "/tmp/x/src/b.ts\n  1:1 error local/no-floating", "sh: rules/no-bad.sh: No such file",
			"c.py: syntax error", "rules/no-floating.js: local/no-floating を読めない"}).Draw(rt, "出力")
		named := slices.ContainsFunc(code, func(f string) bool { return strings.Contains(out, f) })
		if err := guardFailed(1, out, mark, code); (err == nil) != (strings.Contains(out, mark) && named) {
			rt.Fatalf("規則 %q 戻ったコード %q 出力 %q で %v", mark, code, out, err)
		}
	})
}

func TestTheLintGuardFiresOnTheTreeBeforeTheFixWithOnlyTheRuleOverlaid(t *testing.T) {
	project := t.TempDir()
	git := func(args ...string) string {
		cmd := exec.CommandContext(context.Background(), "git", append([]string{"-C", project, "-c", "user.name=t", "-c", "user.email=t@e", "-c", "commit.gpgsign=false"}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	write := func(rel, text string) {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(project, rel)), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(project, rel), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q", "-b", "main")
	write("code", "bad\n")
	write("lint.conf", "\n")
	git("add", ".")
	git("commit", "-q", "-m", "before")
	before := git("rev-parse", "HEAD")
	write("code", "good\n")
	write("rules/no-bad.sh", "if grep -q bad code; then echo 'code:1 no-bad: bad と書かない'; exit 1; fi\n")
	write("lint.conf", "no-bad\n")
	git("add", ".")
	git("commit", "-q", "-m", "after")
	after := git("rev-parse", "HEAD")
	lint := `for r in $(cat lint.conf); do sh rules/$r.sh || exit 1; done`
	places := []string{"rules", "lint.conf"}
	c := NewChecks(nil, nil, nil, (&tickClock{}).Now, Commands{Lint: lint, LintPaths: places, Project: project})
	l := result.Lint{Rule: "no-bad", Files: []string{"rules/no-bad.sh", "lint.conf"}}
	if ok, err := c.Lint(context.Background(), after, after, l); !ok || err != nil {
		t.Fatalf("直した後で通らない %v %v", ok, err)
	}
	if ok, err := c.Lint(context.Background(), before, after, l); ok || err != nil {
		t.Fatalf("直す前で規則が見つけない %v %v", ok, err)
	}
	silent := NewChecks(nil, nil, nil, (&tickClock{}).Now, Commands{Lint: "grep -q good code", LintPaths: places, Project: project})
	if ok, err := silent.Lint(context.Background(), before, after, l); ok || err == nil {
		t.Fatalf("規則の名を出さずに落ちたのを、規則が見つけたと数えた %v %v", ok, err)
	}
	for _, bad := range []result.Lint{{Rule: "no-ugly", Files: l.Files}, {Rule: "no-bad", Files: []string{"../x"}}, {Rule: "no-bad"}, {Rule: "no-bad", Files: []string{"rules/none.sh"}}, {Rule: "no-bad", Files: []string{"code", "lint.conf"}}} {
		if _, err := c.Lint(context.Background(), after, after, bad); err == nil {
			t.Errorf("%+v を回した", bad)
		}
	}
	for _, unset := range []Commands{{Guard: "true", LintPaths: places, Project: project}, {Lint: lint, Project: project}, {Lint: lint, LintPaths: []string{"."}, Project: project}, {Lint: lint, LintPaths: []string{"../rules"}, Project: project}} {
		if _, err := NewChecks(nil, nil, nil, (&tickClock{}).Now, unset).Lint(context.Background(), after, after, l); err == nil {
			t.Fatalf("lint の設定 %+v で回した", unset)
		}
	}
}

func lintRepo(t *testing.T, before, after map[string]string) (string, string, string) {
	project := t.TempDir()
	git := func(args ...string) string {
		out, err := exec.CommandContext(context.Background(), "git", append([]string{"-C", project, "-c", "user.name=t", "-c", "user.email=t@e", "-c", "commit.gpgsign=false"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	commit := func(files map[string]string) string {
		for rel, text := range files {
			mode := os.FileMode(0o600)
			if strings.HasPrefix(text, "#!") {
				mode = 0o700
			}
			if err := os.MkdirAll(filepath.Dir(filepath.Join(project, rel)), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(project, rel), []byte(text), mode); err != nil {
				t.Fatal(err)
			}
		}
		git("add", ".")
		git("commit", "-q", "-m", "c")
		return git("rev-parse", "HEAD")
	}
	git("init", "-q", "-b", "main")
	return project, commit(before), commit(after)
}

func TestTheLintGuardDoesNotCountFailuresTheRuleDidNotFind(t *testing.T) {
	byConf := `for r in $(cat lint.conf); do sh rules/$r.sh || exit 1; done`
	cases := map[string]struct {
		before, after map[string]string
		lint          string
		places        []string
		l             result.Lint
	}{
		"場所が規則のファイルを含まず読み込めない": {map[string]string{"code": "bad\n", "lint.conf": "\n"},
			map[string]string{"code": "good\n", "lint.conf": "no-bad\n", "rules/no-bad.sh": "exit 0\n"}, byConf, []string{"lint.conf"},
			result.Lint{Rule: "no-bad", Files: []string{"lint.conf"}}},
		"直しがコードを変えていない": {map[string]string{"code": "bad\n", "lint.conf": "\n"},
			map[string]string{"code": "bad\n", "lint.conf": "no-bad\n", "rules/no-bad.sh": "if grep -q bad code; then echo 'code:1 no-bad: bad'; exit 1; fi\n"}, byConf, []string{"rules", "lint.conf"},
			result.Lint{Rule: "no-bad", Files: []string{"rules/no-bad.sh", "lint.conf"}}},
		"重ねた規則の実行の権限が落ちる": {map[string]string{"code": "bad\n", "lint.conf": "\n"},
			map[string]string{"code": "good\n", "lint.conf": "no-bad\n", "rules/no-bad.sh": "#!/bin/sh\nexit 0\n"}, `for r in $(cat lint.conf); do ./rules/$r.sh || exit 1; done`, []string{"rules/", "lint.conf"},
			result.Lint{Rule: "no-bad", Files: []string{"rules/no-bad.sh", "lint.conf"}}},
		"直しのコードを重ねた": {map[string]string{"a": "old\n", "b": "old\n", "lint.conf": "\n"},
			map[string]string{"a": "new\n", "b": "new\n", "lint.conf": "mix\n", "rules/mix.sh": "if grep -q new a && grep -q old b; then echo 'b:1 mix: 混ざった'; exit 1; fi\n"}, byConf, []string{"rules/", "lint.conf"},
			result.Lint{Rule: "mix", Files: []string{"rules/mix.sh", "lint.conf", "a"}}},
	}
	for name, c := range cases {
		project, before, after := lintRepo(t, c.before, c.after)
		chk := NewChecks(nil, nil, nil, (&tickClock{}).Now, Commands{Lint: c.lint, LintPaths: c.places, Project: project})
		if ok, err := chk.Lint(context.Background(), before, after, c.l); !ok && err == nil {
			t.Errorf("%s: 直す前の中身で規則が見つけたと数えた", name)
		}
	}
}

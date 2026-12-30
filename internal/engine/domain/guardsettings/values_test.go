//declscope:core

package guardsettings

import (
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

func good() map[string]Text {
	return map[string]Text{"repo": NewText("o/r"), "project": NewText("/p"), "worktrees": NewText("/w"), "prefix": NewText("loop-"), "branch": NewText("main")}
}

func build(m map[string]Text) Values {
	return NewValues(m["repo"], m["project"], m["worktrees"], m["prefix"], m["branch"], NewText(""), NewText(""), false, false)
}

func TestValueProblemsTable(t *testing.T) {
	cases := []struct {
		name   string
		change map[string]Text
		want   string
	}{
		{"all good", nil, ""},
		{"worktrees-dir missing", map[string]Text{"worktrees": NewText("")}, "worktrees-dir が空"},
		{"relative project", map[string]Text{"project": NewText("p")}, "project-dir が絶対パスでない"},
		{"wildcard in project", map[string]Text{"project": NewText("/p/*")}, "project-dir に分ける字・ワイルドカードの字"},
		{"dotdot", map[string]Text{"worktrees": NewText("/w/../x")}, "worktrees-dir に .. がある"},
		{"root", map[string]Text{"worktrees": NewText("/")}, "worktrees-dir が根"},
		{"wildcard prefix", map[string]Text{"prefix": NewText("*")}, "worktree-prefix は空でなく"},
		{"slash prefix", map[string]Text{"prefix": NewText("a/b")}, "worktree-prefix は空でなく"},
		{"repo without name", map[string]Text{"repo": NewText("o/")}, "repo は <owner>/<name> の形"},
		{"repo with two slashes", map[string]Text{"repo": NewText("a/b/c")}, "repo は <owner>/<name> の形"},
		{"bad branch", map[string]Text{"branch": NewText("a..b")}, "main-branch は git のブランチ名の決まり"},
		{"not text prefix", map[string]Text{"prefix": NotText("false")}, "worktree-prefix は文字列にする: false"},
		{"not text branch", map[string]Text{"branch": NotText("123")}, "main-branch は文字列にする: 123"},
		{"not text repo", map[string]Text{"repo": NotText("true")}, "repo は文字列にする: true"},
	}
	for _, c := range cases {
		m := good()
		for k, v := range c.change {
			m[k] = v
		}
		problems := build(m).Problems()
		if c.want == "" {
			if len(problems) != 0 {
				t.Errorf("%s: 断られた %v", c.name, problems)
			}
			continue
		}
		if len(problems) == 0 || !strings.Contains(strings.Join(problems, "\n"), c.want) {
			t.Errorf("%s: 断られない・訳が違う %v", c.name, problems)
		}
	}
}

func TestMainBranchFollowsTheGitRule(t *testing.T) {
	for name, ok := range map[string]bool{"main]": true, "release/1.0": true, "a..b": false, "HEAD": false, "-x": false, "a b": false, "x.lock": false, "a/.b": false, "a//b": false, "end.": false, "": false} {
		if (BranchProblem(name).In(message.Japanese) == "") != ok {
			t.Errorf("%q の判定が違う（通すべき=%v）", name, ok)
		}
	}
}

func TestProblemsAndMergeLinesAreSpokenInTheChosenLanguage(t *testing.T) {
	m := good()
	m["branch"] = NewText("a..b")
	problems := build(m).In(message.English).Problems()
	if want := `main-branch must follow the git branch naming rules (contains .. or @{): "a..b"`; len(problems) != 1 || problems[0] != want {
		t.Errorf("%q", problems)
	}
	wanted := build(good()).In(message.English).Wanted("m", nil)
	merged := Merge(map[string]any{"enabledPlugins": map[string]any{PluginID("m"): false}, "env": map[string]any{"LOOP_REPO": "a/b"}}, wanted)
	lines := strings.Join(append(merged.Blockers(), merged.Summary(true)...), "\n")
	for _, want := range []string{"Not installing the plugin: enabledPlugins.", `Fix: Set env.LOOP_REPO to "o/r" (now "a/b"`, "Added: env.LOOP_ALLOWED_DIRS",
		`Not added because of a conflict: env.LOOP_REPO (now "a/b", the settings give "o/r"; not overwritten)`} {
		if !strings.Contains(lines, want) {
			t.Errorf("%q が無い:\n%s", want, lines)
		}
	}
}

func TestValuesThatPassNeverWidenTheAllowedDirs(t *testing.T) {
	pool := []string{"", "/", "*", "/w", "/w/", "/w/../x", "w", "/w/*", "loop-", "a/b", "..", "/p", "/p:/q", "o/r", "main"}
	rapid.Check(t, func(t *rapid.T) {
		pick := func(label string) Text { return NewText(rapid.SampledFrom(pool).Draw(t, label)) }
		v := NewValues(pick("repo"), pick("project"), pick("worktrees"), pick("prefix"), pick("branch"), NewText(""), NewText(""), false, false)
		if len(v.Problems()) != 0 {
			return
		}
		dirs := v.env()[0].value
		head, tail, _ := strings.Cut(dirs, ":")
		if !strings.HasPrefix(head, "/") || !strings.HasSuffix(head, "*") || strings.Count(dirs, "*") != 1 || strings.Contains(dirs, "..") ||
			head == "/*" || !strings.HasPrefix(tail, "/") || len(tail) < 2 {
			t.Fatalf("広い許す範囲が通った: %q（%v）", dirs, v)
		}
	})
}

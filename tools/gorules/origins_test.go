package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const (
	originsFile         = "origins.json"
	originsNoOriginFile = "no-origin.json"
)

type originsEntry struct {
	Rule     string `json:"rule"`
	Commit   string `json:"commit"`
	Fixed    string `json:"fixed"`
	File     string `json:"file"`
	Note     string `json:"note"`
	NoOrigin string `json:"no_origin"`
}

// WHY: 元が無い規則を origins.json に書けるようにすると、思いつきの規則をエージェントが足せる
func readOrigins(t *testing.T) []originsEntry {
	t.Helper()
	out := make([]originsEntry, 0, len(Rules))
	for _, f := range []struct{ file, key string }{{originsFile, "origins"}, {originsNoOriginFile, "no_origin"}} {
		data, err := os.ReadFile(f.file)
		if err != nil {
			t.Fatalf("%s を読めない: %v", f.file, err)
		}
		var ledger map[string][]originsEntry
		if err := json.Unmarshal(data, &ledger); err != nil {
			t.Fatalf("%s を解けない: %v", f.file, err)
		}
		for _, o := range ledger[f.key] {
			if (o.NoOrigin != "") != (f.file == originsNoOriginFile) {
				t.Errorf("%s の %s: 元が無い規則は %s だけに、元のコミットのある規則は %s だけに書く", f.file, o.Rule, originsNoOriginFile, originsFile)
			}
			out = append(out, o)
		}
	}
	return out
}

func originsTreeAt(t *testing.T, repo, commit string) string {
	t.Helper()
	dir := t.TempDir()
	archive := filepath.Join(dir, "tree.tar")
	tree := filepath.Join(dir, "tree")
	if err := os.Mkdir(tree, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, argv := range [][]string{{"git", "-C", repo, "archive", "--format=tar", "-o", archive, commit}, {"tar", "-xf", archive, "-C", tree}} {
		if out, err := exec.Command(argv[0], argv[1:]...).CombinedOutput(); err != nil {
			t.Fatalf("%v: %v: %s", argv, err, out)
		}
	}
	return tree
}

func TestEveryRuleFiresOnTheBugItCameFrom(t *testing.T) {
	origins := readOrigins(t)
	known := map[string]bool{}
	for _, r := range Rules {
		known[r.ID] = true
	}
	listed := map[string]bool{}
	for _, o := range origins {
		listed[o.Rule] = true
		switch {
		case !known[o.Rule] && !strings.HasPrefix(o.Rule, depguardLedgerPrefix):
			t.Errorf("%s の %s は Rules に無い規則", originsFile, o.Rule)
		case (o.Commit == "") == (o.NoOrigin == "") || (o.Commit == "") != (o.File == "") || (o.Commit == "") != (o.Fixed == ""):
			t.Errorf("%s の %s は、commit と fixed と file の組か、no_origin（元の不具合が無い理由）のどちらか一方だけを書く", originsFile, o.Rule)
		}
	}
	for _, r := range Rules {
		if !listed[r.ID] {
			t.Errorf("%s が %s に無い（止めた不具合の直す前のコミットとファイルを載せる）", r.ID, originsFile)
		}
	}
	for _, problem := range originsProblems(t, filepath.Join("..", ".."), origins) {
		t.Error(problem)
	}
}

// WHY: 直しの前後で鳴り方を比べないと、直しと無関係な別の誤りで鳴る記載が通る
func originsProblems(t *testing.T, repo string, origins []originsEntry) []string {
	fired := map[string]map[[2]string]bool{}
	at := func(commit string) map[[2]string]bool {
		if fired[commit] == nil {
			fired[commit] = map[[2]string]bool{}
			for _, v := range Lint(originsTreeAt(t, repo, commit), DefaultConfig()) {
				fired[commit][[2]string{v.Rule, v.Path}] = true
			}
		}
		return fired[commit]
	}
	var out []string
	for _, o := range origins {
		key, where := [2]string{o.Rule, o.File}, o.Rule+" の "+o.Commit+":"+o.File
		switch {
		case o.Commit == "":
		case o.Fixed == "":
			out = append(out, where+": 元の不具合を直したコミット（fixed）を書く")
		case exec.Command("git", "-C", repo, "merge-base", "--is-ancestor", o.Commit, o.Fixed).Run() != nil:
			out = append(out, where+": 元の不具合のコミットが、直したコミット "+o.Fixed+" より前に無い")
		case !at(o.Commit)[key] || !at(o.Fixed + "^")[key]:
			out = append(out, where+": 元の不具合と、直したコミットの親で鳴らない（規則が元の不具合を止めていない）")
		case at(o.Fixed)[key]:
			out = append(out, where+": 直したコミット "+o.Fixed+" でも鳴る（台帳の直しが止めた不具合でない）")
		}
	}
	return out
}

func originsHistory(t *testing.T, commits ...map[string]string) (string, []string) {
	t.Helper()
	repo := t.TempDir()
	git := func(args ...string) string {
		cmd := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=a", "-c", "user.email=a@example.com"}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q")
	ids := make([]string, 0, len(commits))
	for _, files := range commits {
		for name, body := range files {
			if err := os.WriteFile(filepath.Join(repo, name), []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		git("add", "-A")
		git("commit", "-q", "-m", "a")
		ids = append(ids, git("rev-parse", "HEAD"))
	}
	return repo, ids
}

// WHY: このリポジトリの履歴で確かめると、履歴の無い写しでは何も確かめずに通る
func TestAnOriginIsTiedToTheFixThatStoppedIt(t *testing.T) {
	const rule = "location-error-discard"
	sample := func(name string) string {
		body, err := os.ReadFile(filepath.Join("testdata", rule, filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		return string(body)
	}
	hit, miss := sample("hit/temp.go"), sample("miss/ok.go")
	repo, ids := originsHistory(t,
		map[string]string{"go.mod": sample("hit/go.mod"), "ours.go": miss},
		map[string]string{"ours.go": hit, "other.go": strings.Replace(hit, "func Temp", "func Other", 1)},
		map[string]string{"ours.go": miss},
		map[string]string{"ours.go": miss + "\nfunc Later() {}\n"})
	clean, broken, fixed, later := ids[0], ids[1], ids[2], ids[3]
	for _, c := range []struct {
		name  string
		entry originsEntry
		want  string
	}{
		{"直しが止めた不具合", originsEntry{Commit: broken, Fixed: fixed, File: "ours.go"}, ""},
		{"元のコミットが無い規則", originsEntry{}, ""},
		{"直した後も残る別の誤り", originsEntry{Commit: broken, Fixed: fixed, File: "other.go"}, "でも鳴る"},
		{"不具合が入る前のコミット", originsEntry{Commit: clean, Fixed: fixed, File: "ours.go"}, "鳴らない"},
		{"もう直っていた後のコミットを直しと書いた", originsEntry{Commit: broken, Fixed: later, File: "ours.go"}, "鳴らない"},
		{"直しと元が逆", originsEntry{Commit: fixed, Fixed: broken, File: "ours.go"}, "より前に無い"},
		{"履歴に無いコミット", originsEntry{Commit: strings.Repeat("0", len(fixed)), Fixed: fixed, File: "ours.go"}, "より前に無い"},
		{"直したコミットを書いていない", originsEntry{Commit: broken, File: "ours.go"}, "（fixed）を書く"},
	} {
		c.entry.Rule = rule
		got := strings.Join(originsProblems(t, repo, []originsEntry{c.entry}), "\n")
		if (got == "") != (c.want == "") || !strings.Contains(got, c.want) {
			t.Errorf("%s: 断る理由が %q（期待 %q）", c.name, got, c.want)
		}
	}
}

// WHY: golangci-lint は試験の中で回せないので、設定の拒否の規則は元が無い物として台帳に載せる
func TestEveryGolangciDenyRuleIsListedWithoutOrigin(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", depguardFile))
	if err != nil {
		t.Fatal(err)
	}
	ids, inConfig, listed := depguardDenyRules(string(data)), map[string]bool{}, map[string]bool{}
	for _, id := range ids {
		inConfig[id] = true
	}
	for _, o := range readOrigins(t) {
		if strings.HasPrefix(o.Rule, depguardLedgerPrefix) {
			listed[o.Rule] = true
			if o.NoOrigin == "" || !inConfig[o.Rule] {
				t.Errorf("%s の %s は、%s に無いか、元が無い理由（no_origin）が無い", originsNoOriginFile, o.Rule, depguardFile)
			}
		}
	}
	for _, id := range ids {
		if !listed[id] {
			t.Errorf("%s の自前の拒否の規則 %s が台帳に無い。元の不具合のある規則は tools/gorules の規則にして %s に書き、元が無い規則はオーナーが %s に足す", depguardFile, id, originsFile, originsNoOriginFile)
		}
	}
}

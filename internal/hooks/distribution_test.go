//declscope:core

package hooks

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/hooktest/hookcase"
)

const (
	pluginRel    = "plugins/improvement-loop-guards"
	candidateRel = pluginRel + "/hooks/hooks.json"
	registerRel  = pluginRel + "/hooks/hooks.json"
)

type registration struct {
	Hooks map[string][]struct {
		Matcher string `json:"matcher"`
		Hooks   []struct {
			Type    string `json:"type"`
			Command string `json:"command"`
			Timeout int    `json:"timeout"`
		} `json:"hooks"`
	} `json:"hooks"`
}

var (
	pythonCall  = regexp.MustCompile(`^python3 "\$\{CLAUDE_PLUGIN_ROOT\}/hooks/([a-z-]+)\.py"$`)
	wrapperCall = regexp.MustCompile(`^"\$\{CLAUDE_PLUGIN_ROOT\}/bin/loopctl-hook" ([a-z-]+)$`)
)

func shape(t *testing.T, path string) []string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(repo, path))
	if err != nil {
		t.Fatal(err)
	}
	var reg registration
	if err := json.Unmarshal(data, &reg); err != nil {
		t.Fatal(err)
	}
	out := make([]string, 0, 8)
	for event, groups := range reg.Hooks {
		for _, g := range groups {
			for _, h := range g.Hooks {
				name := ""
				for _, re := range []*regexp.Regexp{pythonCall, wrapperCall} {
					if m := re.FindStringSubmatch(h.Command); m != nil {
						name = m[1]
					}
				}
				if name == "" || h.Type != "command" {
					t.Fatalf("%s: 読めない呼び方 %q", path, h.Command)
				}
				out = append(out, strings.Join([]string{event, g.Matcher, name, fmt.Sprint(h.Timeout)}, " ; "))
			}
		}
	}
	sort.Strings(out)
	return out
}

func TestTheCandidateRegistrationKeepsEveryHookOfTheCurrentOne(t *testing.T) {
	cur, next := shape(t, registerRel), shape(t, candidateRel)
	if strings.Join(cur, "\n") != strings.Join(next, "\n") {
		t.Errorf("登録の候補が今の登録と、道具の前・順・フック・秒数で違う\n今:   %v\n候補: %v", cur, next)
	}
	have := map[string]bool{}
	for _, line := range next {
		have[strings.Split(line, " ; ")[2]] = true
	}
	for _, name := range hookcase.Hooks {
		if !have[name] {
			t.Errorf("登録の候補に %s が無い", name)
		}
	}
	data, err := os.ReadFile(filepath.Join(repo, candidateRel))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "python") {
		t.Error("登録の候補が python を呼んでいる")
	}
}

func TestTheScriptsAreExecutable(t *testing.T) {
	for _, name := range []string{"loopctl-hook", "install"} {
		info, err := os.Stat(filepath.Join(repo, pluginRel, "bin", name))
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode()&0o111 == 0 {
			t.Errorf("%s に実行の権限が無い", name)
		}
	}
}

type site struct {
	plugin, root, bin, source string
	env                       []string
}

func newSite(t *testing.T) site {
	t.Helper()
	dir := realTemp(t)
	copyTree(t, filepath.Join(repo, frozenBaseDir), filepath.Join(dir, "root"))
	plugin := filepath.Join(dir, "root", pluginRel)
	for _, rel := range []string{"bin/loopctl-hook", "bin/install", ".claude-plugin/plugin.json"} {
		data, err := os.ReadFile(filepath.Join(repo, pluginRel, rel))
		if err != nil {
			t.Fatal(err)
		}
		dst := filepath.Join(plugin, rel)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dst, data, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	source, err := filepath.Abs(repo)
	if err != nil {
		t.Fatal(err)
	}
	s := site{plugin: plugin, root: filepath.Join(dir, "root"), bin: filepath.Join(dir, "bin-home"), source: source}
	s.env = append(os.Environ(), "CLAUDE_PLUGIN_ROOT="+plugin, "LOOP_BIN_HOME="+s.bin, "LOOP_HOOK_STRICT=")
	return s
}

func copyTree(t *testing.T, from, to string) {
	t.Helper()
	err := filepath.WalkDir(from, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(from, path)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		dst := filepath.Join(to, rel)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		return os.WriteFile(dst, data, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func (s site) run(t *testing.T, stdin string, name string, args ...string) (string, string, int) {
	t.Helper()
	cmd := exec.Command(filepath.Join(s.plugin, "bin", name), args...)
	cmd.Env = s.env
	cmd.Stdin = strings.NewReader(stdin)
	var out, errOut strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return out.String(), errOut.String(), 0
	case errors.As(err, &exit):
		return out.String(), errOut.String(), exit.ExitCode()
	}
	t.Fatal(err)
	return "", "", -1
}

func TestAnUninstalledWrapperSaysSoAndDoesNotJudge(t *testing.T) {
	s := newSite(t)
	_, msg, code := s.run(t, "{}", "loopctl-hook", "comment-policy")
	if code != 1 || !strings.Contains(msg, "npm install -g improvement-loop@latest") || !strings.Contains(msg, "loopctl setup") || !strings.Contains(msg, "bin/install") {
		t.Errorf("入れる前の包み: 終わり番号 %d、文 %q。1 と、npm とソースの両方の入れ方を指す文を期待する", code, msg)
	}
	s.env = append(s.env, "LOOP_HOOK_STRICT=1")
	if _, _, code := s.run(t, "{}", "loopctl-hook", "comment-policy"); code != 2 {
		t.Errorf("LOOP_HOOK_STRICT=1 の終わり番号は %d。2 を期待する", code)
	}
}

func TestTheInstalledWrapperJudgesLikeLoopctlDirectly(t *testing.T) {
	s := newSite(t)
	if out, msg, code := s.run(t, "", "install", s.source); code != 0 {
		t.Fatalf("入れるコマンドが落ちた: %d %s %s", code, out, msg)
	}
	loopctl, err := hookcase.BuildLoopctl(repo, realTemp(t))
	if err != nil {
		t.Fatal(err)
	}
	cases, err := hookcase.Load(repo)
	if err != nil {
		t.Fatal(err)
	}
	base := frozenBase(repo)
	base.Dir = s.root
	checked, seen := 0, map[string]bool{}
	for _, c := range cases {
		if !c.Bench || seen[c.Hook] {
			continue
		}
		seen[c.Hook] = true
		tree := realTemp(t)
		if err := c.Setup(tree, base); err != nil {
			t.Fatal(err)
		}
		direct, err := hookcase.Run(hookcase.GoArgv(loopctl, c.Hook), c.Input(tree), c.Environ(tree, base), tree)
		if err != nil {
			t.Fatal(err)
		}
		wrapped, err := hookcase.Run([]string{filepath.Join(s.plugin, "bin", "loopctl-hook"), c.Hook}, c.Input(tree), append(c.Environ(tree, base), "LOOP_BIN_HOME="+s.bin), tree)
		if err != nil {
			t.Fatal(err)
		}
		if direct != wrapped {
			t.Errorf("%s: 包み越しの判定が loopctl の直の判定と違う\n直:   %+v\n包み: %+v", c.Name, direct, wrapped)
		}
		checked++
	}
	if checked != len(hookcase.Hooks) {
		t.Errorf("確かめた計測の見本が %d 件。フックは %d 本", checked, len(hookcase.Hooks))
	}
}

func TestInstallRefusesASourceOfAnotherVersionAndAMissingSource(t *testing.T) {
	s := newSite(t)
	if _, msg, code := s.run(t, "", "install", filepath.Join(s.bin, "無い")); code == 0 || !strings.Contains(msg, "ソース") {
		t.Errorf("ソースが無いのに通った: %d %q", code, msg)
	}
	old := filepath.Join(s.plugin, ".claude-plugin", "plugin.json")
	if err := os.WriteFile(old, []byte(`{"version": "0.0.0-other"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, msg, code := s.run(t, "", "install", s.source); code == 0 || !strings.Contains(msg, "版") {
		t.Errorf("版が違うのに通った: %d %q", code, msg)
	}
	if _, err := os.Stat(filepath.Join(s.bin, "0.0.0-other", "loopctl")); err == nil {
		t.Error("版が違うのに実行ファイルを置いた")
	}
}

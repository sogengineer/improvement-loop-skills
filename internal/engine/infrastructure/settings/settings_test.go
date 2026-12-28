//declscope:core

package settings

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/goccy/go-yaml"
)

const exampleRel = "../../../../skills/improvement-loop/references/config.example.yaml"

func TestTheConfigExampleReads(t *testing.T) {
	raw, err := os.ReadFile(exampleRel)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := Read(path)
	if err != nil {
		t.Fatal(err)
	}
	if s.Loop != "/path/to/agent-reports/<loop-name>/harness" || s.Agent != "claude -p" ||
		s.Review != "codex exec --sandbox read-only" || s.Fallback != "fable" || s.Publish != "" || s.MainBranch != "main" || s.Rounds != 3 {
		t.Fatalf("例の読み %+v", s)
	}
	if s.Digest == "" {
		t.Fatalf("設定の中身の指紋が無い %+v", s)
	}
	notify := strings.Replace(string(raw), "question-notify:\n    command: ''", "question-notify:\n    command: 'notify-send x'", 1)
	if err := os.WriteFile(path, []byte(notify), 0o600); err != nil {
		t.Fatal(err)
	}
	if s, err = Read(path); err != nil || s.Notice != "notify-send x" {
		t.Fatalf("通知のコマンドを読めない %q %v", s.Notice, err)
	}
	if err := os.WriteFile(path, []byte("rounds: 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(path); !errors.Is(err, ErrIncomplete) {
		t.Fatalf("要るキーの無い設定 %v", err)
	}
	if Record("/l") != "/l/go-runner.jsonl" || Pinned("/l") != "/l/config.yaml" {
		t.Fatal("置き場の名前")
	}
}

func TestTheReviewerIsNamedOnlyWhenItsCommandTakesNoModel(t *testing.T) {
	for _, c := range []struct {
		review     string
		compatible []string
		want       string
	}{
		{"codex exec --sandbox read-only", nil, "codex"},
		{"env A=1 /opt/bin/codex exec", nil, "codex"},
		{"claude -p --model fable", nil, ""},
		{"/x/claude-headless --effort medium", nil, ""},
		{"my-agent run", []string{"my-agent"}, ""},
	} {
		if got := (Settings{Review: c.review, Compatible: c.compatible}).Reviewer(); got != c.want {
			t.Errorf("%q: %q（%q のはず）", c.review, got, c.want)
		}
	}
}

func TestThePublishCommandIsDescribedAsAShellScript(t *testing.T) {
	for _, rel := range []string{exampleRel, "../../../../skills/improvement-loop/references/setup.md"} {
		raw, err := os.ReadFile(rel)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(raw), "bash <publish-command>") || !strings.Contains(string(raw), "シェルのスクリプトのパスを1つだけ書く") {
			t.Errorf("%s に、出し口がシェルのスクリプトだという説明が無い", rel)
		}
	}
}

func TestFollowLeaseAndGuardSettingsAreRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	text := "reports-dir: /r\nproject-dir: /p\nharness:\n  follow:\n    fetch-seconds: 7\n    pull-seconds: 30\n" +
		"  lease:\n    check-seconds: 7200\n    publish-seconds: 5400\n  guard-test-command: ' go test <file> -run <name> '\n"
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := Read(path)
	if err != nil || s.FetchSeconds != 7 || s.PullSeconds != 30 || s.CheckLeaseSeconds != 7200 || s.PublishLeaseSeconds != 5400 ||
		s.GuardTest != "go test <file> -run <name>" {
		t.Fatalf("間・リース・ガードを読めない: %+v %v", s, err)
	}
	if err := os.WriteFile(path, []byte("reports-dir: /r\nproject-dir: /p\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if s, err = Read(path); err != nil || s.CheckLeaseSeconds != 0 || s.PublishLeaseSeconds != 0 || s.GuardTest != "" {
		t.Fatalf("書かないときの既定: %+v %v", s, err)
	}
}

func TestCheckSettingsReadLikeThePythonEngine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	cases := map[string]Settings{
		"reports-dir: /r\nproject-dir: /p\n": {BaselineCheck: true},
		"reports-dir: /r\nproject-dir: /p\ncheck-command: bun run check\npre-pr-check-command: null\n":           {CheckCommand: "bun run check", BaselineCheck: true},
		"reports-dir: /r\nproject-dir: /p\npre-pr-check-command: ''\nharness:\n  baseline-check: false\n":        {},
		"reports-dir: /r\nproject-dir: /p\npre-pr-check-command: make heavy\nharness:\n  baseline-check: true\n": {PrePRCheck: "make heavy", BaselineCheck: true},
	}
	for text, want := range cases {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		s, err := Read(path)
		if err != nil || s.CheckCommand != want.CheckCommand || s.PrePRCheck != want.PrePRCheck || s.BaselineCheck != want.BaselineCheck {
			t.Fatalf("%q: %+v %v", text, s, err)
		}
	}
}

func TestProjectSettingsAreReadForTheBriefs(t *testing.T) {
	p, err := ReadProject(exampleRel)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Axes) != 3 || p.Axes[0].Name != "事業" || len(p.Legal) != 2 || len(p.Market) != 5 || p.AgentsFile != "AGENTS.md" ||
		p.CheckCommand != "make check" || p.BuildCommand != "make build" || !strings.Contains(p.RefactorRule, "直近 10 本") || p.Verify == "" {
		t.Fatalf("例の読み %+v", p)
	}
	path := filepath.Join(t.TempDir(), "config.yaml")
	text := "verify: none\nobservation-sources:\n  - 名前: ログ\n    見るもの: 回数\nharness:\n  areas: [apps/web, {name: 画面, id: ui}]\n"
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	if p, err = ReadProject(path); err != nil || p.Verify != "" || len(p.Areas) != 2 || p.Areas[1] != "画面" || !strings.HasPrefix(p.Observations[0], "ログ（見るもの: 回数") {
		t.Fatalf("%+v %v", p, err)
	}
}

func TestRunnerCompatibleNamesAndFallbackCommandAreRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	text := "reports-dir: /r\nproject-dir: /p\nprepare-command: ' bun install '\nharness:\n  runner:\n    claude-compatible: [claude-headless]\n    by-role: {second-opinion-fallback: 'h --model fable'}\n"
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := Read(path)
	if err != nil || len(s.Compatible) != 1 || s.Compatible[0] != "claude-headless" || s.FallbackAgent != "h --model fable" || s.PrepareCommand != "bun install" {
		t.Fatalf("%+v %v", s, err)
	}
}

const skillsRel = "../../../../skills/"

// WHY: 構造体に無いキーは黙って捨てられるので、ほかの読み手をここに名指しした物だけを見本に残す
var (
	exampleSkillKeys = map[string]string{
		"max-design-revise-rounds":   "design-revise/SKILL.md",
		"max-revise-rounds":          "diff-second-opinion/SKILL.md",
		"max-fix-attempts":           "implement-with-evidence/SKILL.md",
		"outcome-check-after-rounds": "requirement-impact-review/references/impact-criteria.md",
		"evidence-host":              "implement-with-evidence/SKILL.md",
	}
	exampleLiteralKeys = map[string]string{
		"repo": "../guard/guard.go", "auto-merge": "../guard/guard.go", "discussion-issues": "../guard/guard.go",
		"ui-paths-regex": "../guard/guard.go", "core-value": "project.go", "loop-name": "../../../board/infrastructure/source/finder.go",
		"impact-axes.軸": "project.go", "impact-axes.問い": "project.go",
		"legal-viewpoints.観点": "project.go", "legal-viewpoints.問い": "project.go",
		"market-topics.分野": "project.go", "market-topics.見るもの": "project.go",
		"roles.impact-reviewer":     "../../interface/enginecli/build.go",
		"roles.requirement-analyst": "../../interface/enginecli/build.go",
		"roles.planner-implementer": "../../interface/enginecli/build.go",
		"roles.implementer":         "../../interface/enginecli/build.go",
		"roles.second-opinion":      "../../interface/enginecli/build.go",
	}
)

func TestEveryKeyInTheConfigExampleHasAReader(t *testing.T) {
	raw, err := os.ReadFile(exampleRel)
	if err != nil {
		t.Fatal(err)
	}
	var example map[string]any
	if err := yaml.Unmarshal(raw, &example); err != nil {
		t.Fatal(err)
	}
	for _, key := range unreadKeys("", example, []reflect.Type{reflect.TypeOf(file{}), reflect.TypeOf(projectFile{})}) {
		if !exampleKeyNamedIn(t, key) {
			t.Errorf("見本の %s はどこも読まない。見本から消すか、読み手をこのテストの一覧に名指しする", key)
		}
	}
}

func unreadKeys(path string, value any, types []reflect.Type) (unread []string) {
	switch v := value.(type) {
	case []any:
		var elems []reflect.Type
		for _, typ := range types {
			if typ.Kind() == reflect.Slice {
				elems = append(elems, typ.Elem())
			}
		}
		for _, item := range v {
			unread = append(unread, unreadKeys(path, item, elems)...)
		}
	case map[string]any:
		for key, child := range v {
			name := strings.TrimPrefix(path+"."+key, ".")
			if fields := taggedFields(types, key); len(fields) > 0 {
				unread = append(unread, unreadKeys(name, child, fields)...)
			} else {
				unread = append(unread, name)
			}
		}
	}
	return unread
}

func taggedFields(types []reflect.Type, key string) (found []reflect.Type) {
	for _, typ := range types {
		if typ.Kind() == reflect.Pointer {
			typ = typ.Elem()
		}
		if typ.Kind() != reflect.Struct {
			continue
		}
		for i := 0; i < typ.NumField(); i++ {
			if field := typ.Field(i); field.Tag.Get("yaml") == key {
				found = append(found, field.Type)
			}
		}
	}
	return found
}

func exampleKeyNamedIn(t *testing.T, key string) bool {
	t.Helper()
	source, mark := exampleLiteralKeys[key], `"`+key[strings.LastIndex(key, ".")+1:]+`"`
	if skill, ok := exampleSkillKeys[key]; ok {
		source, mark = skillsRel+skill, "<"+key+">"
	}
	if source == "" {
		return false
	}
	text, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Contains(string(text), mark)
}

func TestTheSetupDocumentDescribesTheGoEngineKeys(t *testing.T) {
	raw, err := os.ReadFile("../../../../skills/improvement-loop/references/setup.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"`harness.follow.fetch-seconds`", "`harness.follow.pull-seconds`",
		"`check-command`・`build-command`", "| `pre-pr-check-command` |", "| `baseline-check` |", "`harness.runner.claude-compatible`",
		"`harness.lease.check-seconds`", "`harness.lease.publish-seconds`", "`harness.guard-test-command`", "| `prepare-command` |"} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("導入の文書に %s の説明が無い", want)
		}
	}
}

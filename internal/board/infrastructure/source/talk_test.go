//declscope:core

package source

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/settings"
)

type talkFake struct {
	source             *Source
	dir, project, loop string
}

const talkScript = `d="$(dirname "$0")"
printf '%s\0' "$@" > "$d/args"
printf '%s' "$LOOP_STEP_AGENT" > "$d/env"
pwd -P > "$d/cwd"
cat > "$d/stdin"
. "$d/reply"
`

// WHY: 実行ファイルを新しく作ると、macOS が毎回調べて1回に0.1秒かかる。元からある sh をリンクで指す
func newTalkFake(t *testing.T, words, extra, reply string) talkFake {
	t.Helper()
	dir, root := t.TempDir(), t.TempDir()
	program, script := filepath.Join(dir, "claude-fake"), filepath.Join(dir, "script")
	if err := os.Symlink("/bin/sh", program); err != nil {
		t.Fatal(err)
	}
	write(t, script, talkScript)
	write(t, filepath.Join(dir, "reply"), reply)
	project := filepath.Join(root, "project")
	if err := os.MkdirAll(project, 0o700); err != nil {
		t.Fatal(err)
	}
	config := filepath.Join(root, "config.yaml")
	write(t, config, "reports-dir: "+root+"\nproject-dir: "+project+"\nharness:\n  runner:\n    command: "+program+" "+script+words+"\n"+extra)
	given, err := settings.Read(config)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(config)
	if err != nil {
		t.Fatal(err)
	}
	write(t, settings.Pinned(given.Loop), string(raw))
	return talkFake{source: &Source{Loop: given.Loop}, dir: dir, project: project, loop: given.Loop}
}

func (f talkFake) kept(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(f.dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

const talkSaid = `{"say":"直しました","draft":{"title":"","change":"c","criteria":["x"]}}`

func talkPrinting(lines ...string) string {
	return "cat <<'END'\n" + strings.Join(lines, "\n") + "\nEND\n"
}

func TestTalkStartsClaudeWithReadOnlyTools(t *testing.T) {
	const role = "roles:\n  requirement-analyst: analyst-model\n"
	reply := talkPrinting(`{"type":"result","structured_output":` + talkSaid + `}`)
	for name, c := range map[string]struct {
		words, extra string
		before       []string
		after        []string
	}{
		"role":         {" -p", role, []string{"-p"}, []string{"--model", "analyst-model"}},
		"given":        {" --model own", role, []string{"--model", "own"}, nil},
		"given joined": {" --model=own", role, []string{"--model=own"}, nil},
		"no role":      {" -p", "roles:\n  design: other\n", []string{"-p"}, nil},
	} {
		t.Setenv("LOOP_STEP_AGENT", "")
		f := newTalkFake(t, c.words, c.extra, reply)
		if _, err := f.source.Talk(context.Background(), []byte(`{"lane":""}`)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		brief, err := os.ReadFile("talk.md")
		if err != nil {
			t.Fatal(err)
		}
		schema, err := os.ReadFile("talk.json")
		if err != nil {
			t.Fatal(err)
		}
		want := append(slices.Clone(c.before), "--output-format", "stream-json", "--verbose", "--permission-mode", "dontAsk", "--no-session-persistence",
			"--tools", "Read,Grep,Glob,StructuredOutput", "--mcp-config", `{"mcpServers":{}}`, "--strict-mcp-config", "--json-schema", string(schema), "--add-dir", f.loop)
		want = append(want, c.after...)
		if got := strings.Split(strings.TrimSuffix(f.kept(t, "args"), "\x00"), "\x00"); !slices.Equal(got, want) {
			t.Errorf("%s: 引数 %q", name, got)
		}
		project, err := filepath.EvalSymlinks(f.project)
		if err != nil {
			t.Fatal(err)
		}
		if f.kept(t, "env") != "1" || strings.TrimSpace(f.kept(t, "cwd")) != project {
			t.Errorf("%s: LOOP_STEP_AGENT=%q フォルダ %q", name, f.kept(t, "env"), f.kept(t, "cwd"))
		}
		if got := f.kept(t, "stdin"); got != string(brief)+`{"lane":""}`+"\n" || !strings.HasSuffix(string(brief), "\n") {
			t.Errorf("%s: 標準入力の終わりが材料でない %q", name, got[max(0, len(got)-80):])
		}
	}
}

func TestTheBriefAsksForTheReplyAndNewDraftInTheLanguageOfTheMaterial(t *testing.T) {
	brief, err := os.ReadFile("talk.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"say は、材料の `language` の言語で書く", "draft に新しく書く字も同じ言語にする", "| `language` |"} {
		if !strings.Contains(string(brief), want) {
			t.Errorf("依頼文に %q が無い", want)
		}
	}
}

func TestTalkFailsWithoutThePinnedSettings(t *testing.T) {
	if _, err := (&Source{Loop: t.TempDir()}).Talk(context.Background(), []byte(`{}`)); err == nil {
		t.Fatal("設定の写しが無いのに起こした")
	}
}

func TestTheSchemaRequiresTheShapeOfTheReply(t *testing.T) {
	type object struct {
		Required   []string                   `json:"required"`
		Properties map[string]json.RawMessage `json:"properties"`
	}
	var top, draft object
	if err := json.Unmarshal([]byte(talkSchema), &top); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(top.Properties["draft"], &draft); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		got  object
		want []string
	}{{top, []string{"say", "draft"}}, {draft, []string{"title", "change", "criteria"}}} {
		if !slices.Equal(c.got.Required, c.want) || len(c.got.Properties) != len(c.want) {
			t.Errorf("必須の欄 %v（%v のはず）", c.got.Required, c.want)
		}
	}
}

package uiprinciples

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/hooks/hookio"
)

const (
	filled   = "# 原則\n本文\n## プロジェクトの例外（既存の決定・要件が優先）\n- なし\n"
	unfilled = "# 原則\n本文\n## プロジェクトの例外（既存の決定・要件が優先）\n- 原則の対象外の画面: <画面>\n"
)

func run(t *testing.T, root, path string, env hookio.Env, principles string) string {
	t.Helper()
	if principles != "" {
		full := filepath.Join(root, ".claude", "ui-design-principles.md")
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(principles), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	data, err := json.Marshal(map[string]any{"tool_input": map[string]any{"file_path": path}, "cwd": root})
	if err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if code := hookio.Run("ui-principles", Main, bytes.NewReader(data), env, &out, &errOut); code != 0 || errOut.Len() > 0 {
		t.Fatalf("終了コード %d・標準エラー %q", code, errOut.String())
	}
	return out.String()
}

func TestTheProjectCopyIsPassedAndAnUnfilledExceptionOnlyWarns(t *testing.T) {
	root := t.TempDir()
	if out := run(t, root, "src/App.tsx", hookio.Env{"CLAUDE_PROJECT_DIR": root}, filled); !strings.Contains(out, "本文") {
		t.Errorf("原則を渡さない: %q", out)
	}
	if out := run(t, root, "src/App.tsx", hookio.Env{}, filled); !strings.Contains(out, "本文") {
		t.Errorf("cwd の写しを読まない: %q", out)
	}
	if out := run(t, root, "src/App.tsx", hookio.Env{"CLAUDE_PROJECT_DIR": root}, unfilled); !strings.Contains(out, `"additionalContext": "警告`) || strings.Contains(out, "本文") {
		t.Errorf("未記入の例外で警告だけにならない: %q", out)
	}
	if out := run(t, root, "server/app.py", hookio.Env{"CLAUDE_PROJECT_DIR": root}, filled); out != "" {
		t.Errorf("画面でないパスで黙らない: %q", out)
	}
}

func TestNoCopyPassesNothingAndAPatternGoCannotReadRefusesTheEdit(t *testing.T) {
	root := t.TempDir()
	if out := run(t, root, "src/App.tsx", hookio.Env{"CLAUDE_PROJECT_DIR": root}, ""); out != "" {
		t.Errorf("写しが無いのに渡した: %q", out)
	}
	for _, pattern := range []string{"(", `src/(?=.*\.tsx)`, `\.tsx\Z`} {
		out := run(t, root, "src/App.tsx", hookio.Env{"LOOP_UI_PATHS_REGEX": pattern}, filled)
		if !strings.Contains(out, `"permissionDecision": "deny"`) || !strings.Contains(out, "LOOP_UI_PATHS_REGEX") {
			t.Errorf("%q: 読めない型で黙った: %q", pattern, out)
		}
	}
}

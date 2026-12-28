//declscope:core

package propertyguard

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
	ledger     = "{\n \"version\": 1,\n \"entries\": [{\"id\": \"P-A-01\", \"claim\": \"a\", \"kind\": \"core\", \"test\": \"tests/test_a_property.py::T::test_a\", \"min_cases\": 100, \"guards\": [\"x.py\"], \"origin\": \"o\"}]\n}"
	cfg        = "SPECIFICATION Spec\nINVARIANT TypeOk\n"
	tlaSpec    = "---- MODULE Spec ----\nVARIABLE x\nTypeOk == x \\in 0..3\nNext == x' = x\n====\n"
	kit        = "skills/improvement-loop/loopctl/tests/property_kit.py"
	cfgPath    = "internal/runner/spec/Spec.cfg"
	tlaPath    = "internal/runner/spec/Spec.tla"
	ledgerPath = "tools/property-ledger/core.json"
)

func tree(t *testing.T) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for rel, body := range map[string]string{".git/HEAD": "", ledgerPath: ledger, cfgPath: cfg, tlaPath: tlaSpec,
		"tests/test_a_property.py": "import unittest\n"} {
		full := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func decide(t *testing.T, payload map[string]any, env hookio.Env) string {
	t.Helper()
	data, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if code := hookio.Run("property-guard", Main, bytes.NewReader(data), env, &out, &errOut); code != 0 || errOut.Len() > 0 {
		t.Fatalf("終了コード %d・標準エラー %q", code, errOut.String())
	}
	return out.String()
}

func write(t *testing.T, root, path, content string) string {
	return decide(t, map[string]any{"tool_name": "Write", "cwd": root, "tool_input": map[string]any{"file_path": path, "content": content}}, hookio.Env{})
}

func bash(t *testing.T, root, command string) string {
	return decide(t, map[string]any{"tool_name": "Bash", "cwd": root, "tool_input": map[string]any{"command": command}}, hookio.Env{})
}

func denied(out string) bool {
	return strings.Contains(out, `"permissionDecision": "deny"`)
}

func TestFullRefuseFilesAreDeniedAndUnguardedPathsAreSilent(t *testing.T) {
	root := tree(t)
	for _, rel := range []string{kit, "tools/property_ledger.py", "tools/check_plan.py", "tools/property-ledger/retired.json",
		"plugins/improvement-loop-guards/hooks/hooks.json", ".claude/settings.local.json", "tools/findings-ledger/kinds.json"} {
		if out := write(t, root, rel, "x"); !denied(out) || !strings.Contains(out, "LOOP_PROPERTY_EDIT=1") {
			t.Errorf("%s: 断らない: %q", rel, out)
		}
	}
	for _, rel := range []string{"README.md", "tools/property-ledger/mutants/core.json", "src/app.py", "tests/test_other.py",
		"unrelated/check_plan.py", "src/test_x_property.py"} {
		if out := write(t, root, rel, "x"); out != "" {
			t.Errorf("%s: 黙らない: %q", rel, out)
		}
	}
}

func TestEveryPathFormHitsTheSameGuard(t *testing.T) {
	root := tree(t)
	for _, form := range []string{ledgerPath, filepath.Join(root, ledgerPath), "./" + ledgerPath, "tools/./property-ledger/core.json",
		"tools/../tools/property-ledger/core.json", "TOOLS/Property-Ledger/CORE.json", "tools//property-ledger/core.json"} {
		if !denied(write(t, root, form, `{"entries": []}`)) {
			t.Errorf("%s: 断らない", form)
		}
	}
	if err := os.Symlink(filepath.Join(root, "tools/property-ledger/retired.json"), filepath.Join(root, "alias.json")); err != nil {
		t.Fatal(err)
	}
	if !denied(write(t, root, "alias.json", "x")) {
		t.Error("リンクの先の守るファイルを断らない")
	}
}

func TestLedgerAllowsOnlyAdditionsThatKeepOldEntriesAsTheyAre(t *testing.T) {
	root := tree(t)
	grown := strings.Replace(ledger, "]\n}", ", {\"id\": \"P-A-02\", \"claim\": \"b\"}]\n}", 1)
	if out := write(t, root, ledgerPath, grown); out != "" {
		t.Errorf("記載の追加を断った: %q", out)
	}
	for name, text := range map[string]string{"値を弱める": strings.Replace(ledger, "100", "1", 1), "記載を消す": `{"version": 1, "entries": []}`,
		"読めない JSON": "{not json", "同じ id を重ねる": strings.Replace(ledger, "]\n}", ", {\"id\": \"P-A-01\", \"claim\": \"z\"}]\n}", 1)} {
		if !denied(write(t, root, ledgerPath, text)) {
			t.Errorf("%s: 断らない", name)
		}
	}
}

func TestCfgAndTlaAllowOnlyNewNamesAndNewDefinitions(t *testing.T) {
	root := tree(t)
	for _, text := range []string{cfg + "INVARIANT Safe\n", cfg + "PROPERTIES\n  Live\n", cfg + "\\* コメント\n"} {
		if out := write(t, root, cfgPath, text); out != "" {
			t.Errorf("%q: 断った: %q", text, out)
		}
	}
	for _, text := range []string{cfg + "CHECK_DEADLOCK FALSE\n", cfg + "check_deadlock   false\n", "SPECIFICATION Spec\n", cfg + "CONSTRAINT Limit\n"} {
		if !denied(write(t, root, cfgPath, text)) {
			t.Errorf("%q: 断らない", text)
		}
	}
	if out := write(t, root, tlaPath, strings.Replace(tlaSpec, "====\n", "Safe == x >= 0\n====\n", 1)); out != "" {
		t.Errorf("定義の追加を断った: %q", out)
	}
	if out := write(t, root, tlaPath, strings.Replace(tlaSpec, "x \\in 0..3", "TRUE", 1)); !strings.Contains(out, "既存の定義 TypeOk") {
		t.Errorf("定義の本文の変更を断らない: %q", out)
	}
}

var denyCommands = []string{
	"sed -i 's/100/1/' tools/property-ledger/core.json",
	"echo x | tee tools/property-ledger/core.json",
	"echo '{}' > tools/property-ledger/core.json",
	"python3 -c \"open('tools/property-ledger/core.json','w').write('')\"",
	"cp /tmp/x tools/property-ledger/core.json",
	"git checkout -- tools/property-ledger/core.json",
	"cat tools/./property-ledger/core.json > /tmp/x",
	"cat tools/property-ledger/core.json $(echo x)",
	"git diff --output=out.txt tools/property-ledger/core.json",
	"echo x > \"${CLAUDE_PLUGIN_ROOT}/hooks/pr-permission.py\"",
	"cd tools && echo x > check_plan.py",
	"git -C tools checkout -- check_plan.py",
	"python3 tools/property_mutants.py edit tools/property-ledger/core.json",
	"claude -p 'x'",
	"bash -c \"claude -p x\"",
}

var allowCommands = []string{
	"python3 tools/property_ledger.py verify --base origin/main",
	"PROPERTY_SEED=P-A-01:3 PROPERTY_FRESH=0 python3 -m unittest tests.test_a_property",
	"echo hi > docs/run_parallel.py",
	"git add tools/property-ledger/kit.json tools/property-ledger/mutants/kit.json",
	"cat tools/property-ledger/core.json 2>/dev/null",
	"ls tools/property-ledger && wc -l tests/test_a_property.py",
	"grep -n 'claude -p' README.md",
	"d=tools/prop; f=${d}erty-ledger/core.json; echo x > \"$f\"",
	"echo x > tools/proper*-ledger/core.json",
}

func TestBashWritesToGuardedPathsAreDeniedAndReadsAreAllowed(t *testing.T) {
	root := tree(t)
	for _, c := range denyCommands {
		if !denied(bash(t, root, c)) {
			t.Errorf("%q: 断らない", c)
		}
	}
	for _, c := range allowCommands {
		if out := bash(t, root, c); out != "" {
			t.Errorf("%q: 断った: %q", c, out)
		}
	}
}

func TestTheHumanEscapeOnlyOpensWithExactlyOne(t *testing.T) {
	root := tree(t)
	payload := map[string]any{"tool_name": "Write", "cwd": root, "tool_input": map[string]any{"file_path": kit, "content": "x"}}
	if out := decide(t, payload, hookio.Env{"LOOP_PROPERTY_EDIT": "1"}); out != "" {
		t.Errorf("LOOP_PROPERTY_EDIT=1 で断った: %q", out)
	}
	for _, v := range []string{"0", "", "true", "yes"} {
		if !denied(decide(t, payload, hookio.Env{"LOOP_PROPERTY_EDIT": v})) {
			t.Errorf("LOOP_PROPERTY_EDIT=%q で通した", v)
		}
	}
}

func TestACwdThatIsNotTextIsDeniedInsteadOfCrashing(t *testing.T) {
	root := tree(t)
	for _, cwd := range []any{1, 1.5, true, []any{"a"}, map[string]any{"a": 1}} {
		for _, payload := range []map[string]any{
			{"tool_name": "Bash", "cwd": cwd, "tool_input": map[string]any{"command": "sed -i '' 's/a/b/' " + filepath.Join(root, ledgerPath)}},
			{"tool_name": "Write", "cwd": cwd, "tool_input": map[string]any{"file_path": ledgerPath, "content": "x"}},
		} {
			if out := decide(t, payload, hookio.Env{}); !denied(out) || !strings.Contains(out, "cwd）が文字列で渡らず") {
				t.Errorf("cwd %v・%v: 断らない: %q", cwd, payload["tool_name"], out)
			}
		}
	}
}

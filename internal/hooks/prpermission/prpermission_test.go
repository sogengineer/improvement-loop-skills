package prpermission

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/hooks/hookio"
)

const (
	inside  = "/work/worktrees/proj-x"
	outside = "/work/other-project"
)

func run(t *testing.T, extra map[string]string, cwd, command string) string {
	t.Helper()
	env := hookio.Env{"LOOP_ALLOWED_DIRS": "/work/worktrees/proj-*:/work/checkout", "LOOP_REPO": "owner/name"}
	for k, v := range extra {
		env[k] = v
	}
	data, err := json.Marshal(map[string]any{"tool_input": map[string]any{"command": command}, "cwd": cwd})
	if err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if code := hookio.Run("pr-permission", Main, bytes.NewReader(data), env, &out, &errOut); code != 0 || errOut.Len() > 0 {
		t.Fatalf("終了コード %d・標準エラー %q", code, errOut.String())
	}
	return out.String()
}

var merge = map[string]string{"LOOP_ALLOW_MERGE": "1"}
var issues = map[string]string{"LOOP_ALLOW_ISSUES": "1"}

func TestTheTableOfThePythonHookDecidesTheSame(t *testing.T) {
	cases := []struct {
		env     map[string]string
		cwd     string
		command string
		allowed bool
	}{
		{nil, inside, "git push -u origin feature/a", false},
		{nil, inside, "gh pr create --draft --title t --body-file b.md", false},
		{merge, inside, "gh pr merge 1 --body-file x.md | cat", false},
		{merge, inside, `gh pr merge 1 --body "$(cat x)"`, false},
		{nil, inside, "gh pr merge 1 --squash --delete-branch", false},
		{merge, inside, "gh pr merge 1 --squash --delete-branch", true},
		{map[string]string{"LOOP_ALLOW_MERGE": "0"}, inside, "gh pr merge 1 --squash", false},
		{nil, "/work/checkout-other", "git push -u origin feature/a", false},
		{merge, outside, "gh pr merge --repo owner/name 1 --body-file x.md", true},
		{merge, outside, "gh pr merge --repo owner/name-other 1 --body-file x.md", false},
		{merge, outside, "gh pr merge --repo=owner/name 1 --body-file x.md", true},
		{merge, outside, "gh pr merge -R owner/name 1 --body-file x.md", true},
		{merge, outside, "gh pr merge --repo owner/name -Rother/repo 1 --body-file x.md", false},
		{merge, outside, "gh pr merge --repo owner/name https://github.com/other/repo/pull/1 --body-file x.md", false},
		{merge, inside, "gh pr merge 1 --body-file =gh", false},
		{issues, inside, "gh issue create --title t --body-file b.md --label loop", true},
		{map[string]string{"LOOP_ALLOW_ISSUES": " YES "}, inside, "gh issue view 1", true},
		{issues, inside, "gh issue new --title t", false},
		{issues, outside, "gh issue view -R=owner/name 1", true},
		{issues, inside, "gh issue view 1 -cw", false},
		{issues, inside, "gh issue edit 23 34 --add-label x", false},
		{issues, inside, "gh issue edit +1 +2 --add-label x", false},
		{issues, inside, "gh issue edit 23 --parent=100", true},
		{map[string]string{"LOOP_ALLOW_ISSUES": "1", "GH_REPO": "other/repo"}, inside, "gh issue close 1", false},
		{map[string]string{"LOOP_ALLOW_ISSUES": "1", "GH_REPO": "owner/name"}, inside, "gh issue close 1", true},
		{map[string]string{"LOOP_ALLOW_ISSUES": "1", "LOOP_ALLOWED_DIRS": "", "LOOP_REPO": ""}, inside, "gh issue view 1", false},
	}
	for _, c := range cases {
		out := run(t, c.env, c.cwd, c.command)
		if got := strings.Contains(out, `"permissionDecision": "allow"`); got != c.allowed {
			t.Errorf("%q: 許す=%v を期待したが %q", c.command, c.allowed, out)
		}
	}
}

func TestRefusedHandledFormsGetTheReasonAsContextAndOthersStaySilent(t *testing.T) {
	for command, needle := range map[string]string{
		"cd /work/checkout && git push -u origin feature/a": "cd で移らず",
		`gh pr create --title "a (b)" --body-file b.md`:     "全角",
		"git push -u origin feature/a":                      "核の 7.publish",
		"gh pr ready 1":                                     "merge（LOOP_ALLOW_MERGE が有効なとき）だけ",
		"gh pr comment 1 --body 'x":                         "引用符",
	} {
		out := run(t, nil, inside, command)
		if !strings.Contains(out, "既定の確認に回り") || !strings.Contains(out, needle) || strings.Contains(out, "permissionDecision") {
			t.Errorf("%q: 理由 %q の文脈が無い: %q", command, needle, out)
		}
	}
	for _, command := range []string{"ls -la", "git -C . push origin feature/a", "echo gh pr create", "gh repo view", ""} {
		if out := run(t, nil, inside, command); out != "" {
			t.Errorf("%q: 黙らない: %q", command, out)
		}
	}
}

func TestNonPrintableCharactersAreShownLikePythonRepr(t *testing.T) {
	out := run(t, nil, inside, "gh pr create\t--title\x01 t;")
	if !strings.Contains(out, `使えない記号 '\\x01' '\\t' ; を含む`) {
		t.Errorf("記号の見せ方が Python の repr と違う: %q", out)
	}
}

func TestACwdThatIsNotTextNeverSkipsTheConfirmation(t *testing.T) {
	env := hookio.Env{"LOOP_ALLOWED_DIRS": "/work/worktrees/proj-*", "LOOP_REPO": "owner/name", "LOOP_ALLOW_ISSUES": "1"}
	for _, cwd := range []any{map[string]any{}, []any{}, 1.5, true, false, 0} {
		for _, command := range []string{"gh issue create --title x --body-file b.md", "gh issue create --repo owner/name --title x --body-file b.md"} {
			data, err := json.Marshal(map[string]any{"tool_input": map[string]any{"command": command}, "cwd": cwd})
			if err != nil {
				t.Fatal(err)
			}
			var out, errOut bytes.Buffer
			code := hookio.Run("pr-permission", Main, bytes.NewReader(data), env, &out, &errOut)
			if code != 0 || !strings.Contains(out.String(), "cwd）が文字列で渡らなかった") || strings.Contains(out.String(), `"allow"`) {
				t.Errorf("cwd %v・%q: 終了コード %d・出力 %q・標準エラー %q", cwd, command, code, out.String(), errOut.String())
			}
		}
	}
}

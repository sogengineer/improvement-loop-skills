package uiprinciples

import (
	"errors"
	"io"
	"regexp"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/hooks/hookio"
)

const (
	defaultPrinciples = ".claude/ui-design-principles.md"
	exceptionsHeading = "## プロジェクトの例外"
	unfilledMark      = "<画面>"
)

var defaultTarget = regexp.MustCompile(`(^|/)src/.*\.(tsx|jsx|css|html)\n?$`)

func exceptionsUnfilled(text string) bool {
	_, section, found := strings.Cut(text, exceptionsHeading)
	return !found || strings.Contains(section, unfilledMark)
}

func principlesPath(payload map[string]any, env hookio.Env) (string, error) {
	if configured := env["LOOP_UI_PRINCIPLES_FILE"]; configured != "" {
		return configured, nil
	}
	root := hookio.Or(env["CLAUDE_PROJECT_DIR"], hookio.Get(payload, "cwd", nil), "")
	if !hookio.Truthy(root) {
		wd, err := hookio.Getwd()
		if err != nil {
			return "", err
		}
		root = wd
	}
	dir, err := hookio.Str(root)
	if err != nil {
		return "", err
	}
	return hookio.Join(dir, defaultPrinciples), nil
}

func Main(stdin []byte, env hookio.Env, stdout, _ io.Writer) (int, error) {
	v, ok := hookio.Load(stdin)
	if !ok {
		return 0, nil
	}
	re, refusal := hookio.PathPattern(env, "LOOP_UI_PATHS_REGEX", defaultTarget)
	if refusal != "" {
		return 0, hookio.Print(stdout, hookio.Deny(refusal))
	}
	payload, err := hookio.MustDict(v)
	if err != nil {
		return 0, err
	}
	input, err := hookio.MustDict(hookio.Or(hookio.Get(payload, "tool_input", nil), map[string]any{}))
	if err != nil {
		return 0, err
	}
	path, err := hookio.Str(hookio.Or(hookio.Get(input, "file_path", nil), hookio.Get(input, "path", nil), ""))
	if err != nil {
		return 0, err
	}
	if !re.MatchString(strings.ReplaceAll(path, "\\", "/")) {
		return 0, nil
	}
	file, err := principlesPath(payload, env)
	if err != nil {
		return 0, err
	}
	text, err := hookio.ReadText(file)
	if errors.Is(err, hookio.ErrNotUTF8) {
		return 0, hookio.Fail("設計原則のファイルを UTF-8 として読めない")
	}
	if err != nil {
		return 0, nil
	}
	context := "画面のファイルを編集しています。次の UI/UX の設計原則は、新しく書く・変える箇所だけに当てる" +
		"（触ったファイルの既存の箇所を直しに行かない）。例外の節が原則より優先する。\n\n" + text
	if exceptionsUnfilled(text) {
		context = "警告: UI/UX の設計原則の「プロジェクトの例外」の節が未記入のため、原則を渡していない" +
			"（ui-design-principles.md の例外の節を埋めるか「なし」と書く）。"
	}
	return 0, hookio.Print(stdout, hookio.Context(context))
}

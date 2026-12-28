//declscope:core

package propertyguard

import (
	"errors"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/hooks/hookio"
	"github.com/sogengineer/improvement-loop-skills/internal/hooks/shlex"
)

func scan(command string) ([]string, bool) {
	text := []rune(fdRedirect.ReplaceAllString(command, " "))
	var segments []string
	var current []rune
	var quote rune
	risky := false
	starts := func(i int, s string) bool {
		return i+1 < len(text) && text[i] == rune(s[0]) && text[i+1] == rune(s[1])
	}
	for i := 0; i < len(text); i++ {
		ch := text[i]
		switch {
		case quote == '\'':
			current = append(current, ch)
			if ch == '\'' {
				quote = 0
			}
		case ch == '\\' && i+1 < len(text):
			current = append(current, ch, text[i+1])
			i++
		case quote == '"':
			current = append(current, ch)
			if ch == '"' {
				quote = 0
			} else if ch == '`' || starts(i, "$(") {
				risky = true
			}
		case ch == '\'' || ch == '"':
			quote = ch
			current = append(current, ch)
		case ch == '`' || starts(i, "$(") || starts(i, "<(") || ch == '>':
			risky = true
			current = append(current, ch)
		case strings.ContainsRune(";&|\n()", ch):
			segments = append(segments, string(current))
			current = current[:0]
		default:
			current = append(current, ch)
		}
	}
	segments = append(segments, string(current))
	var out []string
	for _, s := range segments {
		if s = hookio.Strip(s); s != "" {
			out = append(out, s)
		}
	}
	return out, risky
}

func words(segment string) ([]string, bool) {
	w, err := shlex.Split(segment)
	return w, err == nil
}

func isReadOnly(w []string) bool {
	for len(w) > 0 && envPrefix.MatchString(w[0]) {
		w = w[1:]
	}
	if len(w) == 0 {
		return true
	}
	head := hookio.Basename(w[0])
	if strings.Contains(w[0], "=") {
		return false
	}
	for _, x := range w {
		if strings.HasPrefix(x, "--output") {
			return false
		}
	}
	if readCommands[head] {
		return true
	}
	switch head {
	case "git":
		rest := w[1:]
		for len(rest) >= 2 && (rest[0] == "-C" || rest[0] == "--no-pager" || rest[0] == "-c") {
			if rest[0] == "--no-pager" {
				rest = rest[1:]
			} else {
				rest = rest[2:]
			}
		}
		return len(rest) > 0 && (gitRead[rest[0]] || rest[0] == "add")
	case "loopctl":
		return len(w) > 3 && w[1] == "dev" && ((readTools[w[2]] && w[3] != "quarantine") ||
			(w[2] == "ledger" && len(w) > 4 && gateArgs[w[3]] == w[4]))
	case "go":
		return len(w) > 1 && w[1] == "test" && !writesFiles(w[2:])
	case "python3", "python":
		return (len(w) >= 3 && w[1] == "-m" && w[2] == "unittest") ||
			(len(w) > 1 && readScripts[hookio.Basename(w[1])]) ||
			(len(w) > 2 && gateScripts[hookio.Basename(w[1])] != "" && gateScripts[hookio.Basename(w[1])] == w[2])
	}
	return readScripts[head]
}

func isNestedClaude(w []string, depth int) bool {
	if len(w) == 0 || depth > 3 {
		return false
	}
	rest := w
	for len(rest) > 0 && (strings.Contains(rest[0], "=") || wrappers[hookio.Basename(rest[0])]) {
		rest = rest[1:]
	}
	if len(rest) == 0 {
		return false
	}
	head := hookio.Basename(rest[0])
	if head == "claude" || head == "claude-headless" {
		for _, x := range rest[1:] {
			if strings.HasPrefix(x, "-") {
				return true
			}
		}
		return false
	}
	if shells[head] {
		for i, x := range rest {
			if x != "-c" {
				continue
			}
			if i+1 >= len(rest) {
				return false
			}
			inner, ok := words(rest[i+1])
			return ok && len(inner) > 0 && isNestedClaude(inner, depth+1)
		}
	}
	return false
}

func mayTouchGuarded(segments []string, cwd string) (bool, error) {
	seen := false
	for _, segment := range segments {
		w, ok := words(segment)
		if !ok {
			return true, nil
		}
		first := ""
		if len(w) > 0 {
			first = w[0]
		}
		switch hookio.Basename(first) {
		case "cd", "pushd", "popd":
			return true, nil
		}
		for _, x := range w {
			if x == "-C" {
				return true, nil
			}
		}
		for _, x := range w {
			if !hasMarker(x) {
				continue
			}
			seen = true
			path := x
			if strings.HasPrefix(x, "--") && strings.Contains(x, "=") {
				path = strings.SplitN(x, "=", 2)[1]
			}
			path = redirect.ReplaceAllString(path, "")
			if !cleanPath.MatchString(path) {
				return true, nil
			}
			kind, err := classify(path, cwd)
			if err != nil || kind != "" {
				return err == nil, err
			}
		}
	}
	return !seen, nil
}

// WHY: cd や -C で移った先から相対で書くと親フォルダの字が出ないので、根からの相対に直しても照らす
func markedFrom(segments []string, cwd string) bool {
	root, hasRoot, err := repoRoot(hookio.Join(cwd, "-"))
	for _, segment := range segments {
		w, _ := words(segment)
		for i, x := range w {
			at := x
			if !hookio.IsAbs(x) {
				at = hookio.Join(cwd, x)
			}
			if rel, relErr := hookio.Relpath(at, root); err == nil && hasRoot && relErr == nil && hasMarker(rel) {
				return true
			}
			if i > 0 && (w[i-1] == "-C" || i == 1 && (hookio.Basename(w[0]) == "cd" || hookio.Basename(w[0]) == "pushd")) {
				cwd = at
			}
		}
	}
	return false
}

func dropDotSlash(s string) string {
	runes := []rune(s)
	var out []rune
	for i := 0; i < len(runes); i++ {
		if runes[i] == '.' && i+1 < len(runes) && runes[i+1] == '/' &&
			(i == 0 || (runes[i-1] != '.' && !hookio.IsWord(runes[i-1]))) {
			i++
			continue
		}
		out = append(out, runes[i])
	}
	return string(out)
}

func bashDecision(payload map[string]any) (string, error) {
	input, err := hookio.MustDict(hookio.Or(hookio.Get(payload, "tool_input", nil), map[string]any{}))
	if err != nil {
		return "", err
	}
	command, err := hookio.Str(hookio.Get(input, "command", ""))
	if err != nil {
		return "", err
	}
	segments, risky := scan(command)
	for _, segment := range segments {
		w, _ := words(segment)
		if isNestedClaude(w, 0) {
			return "入れ子の claude の起動は断る（設定なしで起こした先は、このフックの外になる）。" + humanWay, nil
		}
	}
	flat := hookio.Lower(slashes.ReplaceAllString(dropDotSlash(strings.ReplaceAll(command, "\\", "/")), "/"))
	flat = dotSegment.ReplaceAllString(flat, "/")
	cwd, cwdErr := projectCwd(payload)
	marked := hasMarker(flat) || cwdErr == nil && markedFrom(segments, cwd)
	if marked {
		if errors.Is(cwdErr, errCwdNotText) {
			return cwdNotTextReason + humanWay, nil
		}
		if cwdErr != nil {
			return "", cwdErr
		}
		var err error
		if marked, err = mayTouchGuarded(segments, cwd); err != nil {
			return "", err
		}
	}
	if !marked {
		return "", nil
	}
	readOnly := true
	for _, s := range segments {
		w, ok := words(s)
		if ok && !isReadOnly(w) {
			readOnly = false
		}
	}
	if risky || !readOnly {
		return "性質の守りのファイル・フォルダ（台帳・性質のテスト・検査の口・フック・設定）を指す字があり、読むだけの型" +
			"（cat・grep・git diff・python3 -m unittest など。リダイレクト・tee・sed -i・cp・mv・git checkout・python3 -c を含まないもの）" +
			"に合わないコマンドは断る。" + humanWay, nil
	}
	return "", nil
}

// WHY: go test は読むだけの型でも、-o・-c・profile・-fuzz などを付けるとファイルを書く
func writesFiles(flags []string) bool {
	for _, x := range flags {
		name, _, _ := strings.Cut(strings.TrimLeft(x, "-"), "=")
		if strings.HasPrefix(x, "-") && (writeFlags[name] || strings.HasSuffix(name, "profile")) {
			return true
		}
	}
	return false
}

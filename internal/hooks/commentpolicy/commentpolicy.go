//declscope:core

package commentpolicy

import (
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/sogengineer/improvement-loop-skills/internal/hooks/hookio"
)

const (
	sp     = hookio.SpaceClass
	docMax = 100
)

var (
	defaultTarget = regexp.MustCompile(`\.(ts|tsx|js|jsx|mjs|py|rb|go|rs|java|kt|swift)\n?$`)
	lineComment   = regexp.MustCompile(`^` + sp + `*(?://+|/\*+|\{/\*)` + sp + `*(.*?)` + sp + `*(?:\*/\}?)?` + sp + `*$`)
	hashHead      = regexp.MustCompile(`^` + sp + `*#(.*)$`)
	hashBody      = regexp.MustCompile(`^` + sp + `*(.*?)` + sp + `*$`)
	hashSpaced    = regexp.MustCompile(`^(?:` + sp + `+(.*?))?` + sp + `*$`)
	oneLineDoc    = regexp.MustCompile(`^` + sp + `*/\*\*` + sp + `*(.+?)` + sp + `*\*/` + sp + `*$`)
	blockOpen     = regexp.MustCompile(`^` + sp + `*/\*\*?` + sp + `*$`)
	blockContinue = regexp.MustCompile(`^` + sp + `*\*(?:` + sp + `|$)`)
	tripleQuote   = regexp.MustCompile(`"""|'''`)
	directive     = regexp.MustCompile(`(?i)^(?:` +
		`biome-ignore|eslint(?:[-` + `\t\n\v\f\r\x1c-\x20\x{85}\x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}` + `]|$)|@ts-|@vitest|@vite-ignore|<reference|prettier-ignore|@jsx|@flow|@refresh|@license|@preserve` +
		`|@generated|@formatter|istanbul` + sp + `+ignore|c8` + sp + `+ignore|v8` + sp + `+ignore|webpackChunkName|#?__PURE__|#?` + sp + `*sourceMappingURL` +
		`|go:|nolint|declscope:|lint:|\+build|line` + sp + `+` + hookio.NotSpaceClass + `+:\p{Nd}+|export` + sp + `+` + hookio.WordClass + `+$` +
		`|noqa|type:` + sp + `*` + hookio.NotSpaceClass + `|pragma[:` + `\t\n\v\f\r\x1c-\x20\x{85}\x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}` + `]|ruff:|fmt:|pylint:|mypy:|pyright:|pytype:|pyre-|isort:|flake8:|nosec|yapf:|autopep8:` +
		`|(?:-\*-` + sp + `*)?(?:en)?coding[:=]` + sp + `*[-\p{L}\p{N}_.]+` +
		`|frozen_string_literal:|rubocop:|typed:` +
		`|swiftlint:|swift-format-ignore|swift-tools-version` +
		`|NOPMD|CHECKSTYLE:|noinspection|ktlint` +
		`|Copyright|SPDX-License-Identifier|Licensed under|Code generated` +
		`)`)
	codeLike   = regexp.MustCompile(`^(const |let |var |import |export |return |if \(|for \(|await |console\.)|[;{}]` + sp + `*$`)
	hashLangs  = map[string]bool{".py": true, ".rb": true}
	slashLangs = map[string]bool{".ts": true, ".tsx": true, ".js": true, ".jsx": true, ".mjs": true, ".go": true, ".rs": true,
		".java": true, ".kt": true, ".swift": true}

	trailingWhy   = regexp.MustCompile(`(?://|#)` + sp + `*WHY:(.*)$`)
	notReason     = regexp.MustCompile(`^(?:(?:新設|新規|注意|注|補足|備考|メモ|TODO|FIXME|NOTE|HACK|XXX)[:：]|(?:同上|上の理由|同じ理由|上と同じ)。?$|上と同じ理由(?:で|なので)|<[^<>]*>$)`)
	docstring     = regexp.MustCompile(`^` + sp + `*[rRbBuUfF]{0,2}(?:"""(.+?)"""|'''(.+?)''')` + sp + `*$`)
	uncountedLine = regexp.MustCompile(`^//(?:go:(?:build|generate|embed) |declscope:|nolint)`)
)

// WHY: 本文の場所が分からないときに黙ると、決まりが渡っていないことに誰も気づけない
const policyUnknown = "コメントの決まりの本文（comment-policy.md）を渡せなかった。フックの置き場を示す環境変数 CLAUDE_PLUGIN_ROOT が無いので、本文の場所が分からない。"

type Flag struct{ Kind, Body string }

func ext(path string) string {
	base := hookio.Basename(path)
	dot := strings.LastIndex(base, ".")
	if dot <= 0 || strings.Trim(base[:dot], ".") == "" {
		return ""
	}
	return base[dot:]
}

func syntax(path string) (bool, bool) {
	e := hookio.Lower(ext(path))
	switch {
	case hashLangs[e]:
		return true, false
	case slashLangs[e]:
		return false, true
	}
	return true, true
}

func hashMatch(raw string, spaced bool) (string, bool) {
	m := hashHead.FindStringSubmatch(raw)
	if m == nil || strings.HasPrefix(m[1], "!") {
		return "", false
	}
	if spaced {
		s := hashSpaced.FindStringSubmatch(m[1])
		if s == nil {
			return "", false
		}
		return s[1], true
	}
	return hashBody.FindStringSubmatch(m[1])[1], true
}

func oddQuotes(line string) bool {
	return len(tripleQuote.FindAllStringIndex(line, -1))%2 == 1
}

// WHY: 理由の行でも2行続くと lint が落とすので、隣がコメントの行は知らせから外さない
func chainedComments(text string) map[string]bool {
	chained := map[string]bool{}
	previous := ""
	lines := hookio.SplitLines(text)
	for i, raw := range lines {
		line := hookio.Strip(raw)
		switch {
		case !strings.HasPrefix(line, "//"):
			previous = ""
		case !uncountedLine.MatchString(line) && (line != "//" || i+1 == len(lines) || !strings.HasPrefix(hookio.Strip(lines[i+1]), "//declscope:")):
			if previous != "" {
				chained[previous], chained[line] = true, true
			}
			previous = line
		}
	}
	return chained
}

// WHY: 足した行だけを詰めると離れた行が隣り合うので、2行続くかは書き込む文のまま見る
func writtenText(input map[string]any) string {
	if edits, ok := input["edits"].([]any); ok {
		parts := make([]string, 0, len(edits))
		for _, e := range edits {
			edit, _ := e.(map[string]any)
			part, _ := edit["new_string"].(string)
			parts = append(parts, part)
		}
		return strings.Join(parts, "\n\n")
	}
	if added, ok := input["new_string"].(string); ok {
		return added
	}
	content, _ := input["content"].(string)
	return content
}

func SuspiciousLines(text, written, path string) []Flag {
	useHash, useSlash := syntax(path)
	goFile, chained := hookio.Lower(ext(path)) == ".go", chainedComments(written)
	spaced := useHash && useSlash
	var out []Flag
	inBlock, inString := false, false
	const multi = "複数行のコメント（1行にする）"
	for _, raw := range hookio.SplitLines(text) {
		stripped := hookio.Strip(raw)
		if inString {
			inString = !oddQuotes(raw)
			continue
		}
		if useHash && oddQuotes(raw) {
			inString = true
			continue
		}
		if useSlash && inBlock {
			inBlock = !strings.Contains(stripped, "*/")
			if stripped != "*" && stripped != "*/" {
				out = append(out, Flag{multi, stripped})
			}
			continue
		}
		if useSlash {
			if one := oneLineDoc.FindStringSubmatch(raw); one != nil {
				if goFile {
					out = append(out, Flag{"塊のコメント（/* … */）", stripped})
				} else if utf8.RuneCountInString(one[1]) > docMax {
					out = append(out, Flag{"100字を超える1行のコメント", one[1]})
				}
				continue
			}
			if blockOpen.MatchString(raw) {
				inBlock = true
				out = append(out, Flag{multi, stripped})
				continue
			}
			if blockContinue.MatchString(raw) && stripped != "*" && stripped != "*/" {
				out = append(out, Flag{multi, stripped})
				continue
			}
		}
		body, matched := "", false
		if useSlash {
			if m := lineComment.FindStringSubmatch(raw); m != nil {
				body, matched = m[1], true
			}
		}
		if !matched && useHash {
			body, matched = hashMatch(raw, spaced)
		}
		body = hookio.Strip(body)
		if !matched || body == "" || directive.MatchString(body) {
			continue
		}
		reason, why := strings.CutPrefix(stripped, "// WHY:")
		if goFile && why && hookio.Strip(reason) != "" && !chained[stripped] {
			continue
		}
		kind := "説明のコメント（書かない）"
		if codeLike.MatchString(body) {
			kind = "コメントアウトしたコード"
		}
		out = append(out, Flag{kind, body})
	}
	return out
}

func commentOf(raw string, useHash, useSlash bool) (string, bool) {
	if useSlash {
		if one := oneLineDoc.FindStringSubmatch(raw); one != nil {
			return one[1], true
		}
		if m := lineComment.FindStringSubmatch(raw); m != nil {
			return m[1], false
		}
		if blockContinue.MatchString(raw) {
			return strings.TrimPrefix(hookio.Strip(raw), "*"), false
		}
	}
	if useHash {
		if body, ok := hashMatch(raw, useSlash); ok {
			return body, false
		}
	}
	if at := trailingWhy.FindStringIndex(raw); at != nil {
		return raw[at[0]:], false
	}
	return "", false
}

func brokenRules(text, path string) []Flag {
	useHash, useSlash := syntax(path)
	var out []Flag
	for _, raw := range hookio.SplitLines(text) {
		body, doc := commentOf(raw, useHash, useSlash)
		if m := docstring.FindStringSubmatch(raw); m != nil && hookio.Lower(ext(path)) == ".py" {
			body = m[1] + m[2]
		}
		body = hookio.Strip(body)
		if body == "" {
			continue
		}
		if ref := findDocumentRef(body); ref != "" {
			out = append(out, Flag{"文書の番号「" + ref + "」（読む人はその文書を開けない。番号を消し、理由そのものを書く。書けなければコメントごと消す）", body})
		}
		reason := body
		if _, rest, why := strings.Cut(body, "WHY:"); why {
			reason = hookio.Strip(rest)
			if notReason.MatchString(reason) {
				out = append(out, Flag{"WHY: の後が理由になっていない（こうしないと何が起きるかを書く。書けなければ消す）", body})
			}
		}
		if !doc && utf8.RuneCountInString(reason) > docMax {
			out = append(out, Flag{"100字を超えるコメント（1行・100字まで）", body})
		}
	}
	return out
}

func withoutExisting(newText, oldText string) string {
	existing := map[string]int{}
	for _, line := range hookio.SplitLines(oldText) {
		existing[hookio.Strip(line)]++
	}
	var kept []string
	for _, line := range hookio.SplitLines(newText) {
		key := hookio.Strip(line)
		if existing[key] > 0 {
			existing[key]--
			continue
		}
		kept = append(kept, line)
	}
	return strings.Join(kept, "\n")
}

func text(m map[string]any, key string) (string, error) {
	return hookio.Str(hookio.Or(hookio.Get(m, key, nil), ""))
}

func editText(m map[string]any) (string, error) {
	added, err := text(m, "new_string")
	if err != nil {
		return "", err
	}
	existing, err := text(m, "old_string")
	if err != nil {
		return "", err
	}
	return withoutExisting(added, existing), nil
}

func AddedText(input map[string]any) (string, error) {
	if _, ok := input["new_string"]; ok {
		return editText(input)
	}
	if _, ok := input["edits"]; ok {
		edits := hookio.Or(input["edits"], []any{})
		list, ok := edits.([]any)
		if !ok {
			return "", hookio.Fail("edits が並びでない")
		}
		parts := make([]string, 0, len(list))
		for _, e := range list {
			edit, err := hookio.MustDict(hookio.Or(e, map[string]any{}))
			if err != nil {
				return "", err
			}
			part, err := editText(edit)
			if err != nil {
				return "", err
			}
			parts = append(parts, part)
		}
		return strings.Join(parts, "\n"), nil
	}
	return text(input, "content")
}

func Main(stdin []byte, env hookio.Env, stdout, _ io.Writer) (int, error) {
	v, ok := hookio.Load(stdin)
	if !ok {
		return 0, nil
	}
	re, refusal := hookio.PathPattern(env, "LOOP_CODE_PATHS_REGEX", defaultTarget)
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
	policy := policyUnknown
	if root := env["CLAUDE_PLUGIN_ROOT"]; root != "" {
		read, err := hookio.ReadText(hookio.Join(root, "hooks", "comment-policy.md"))
		if errors.Is(err, hookio.ErrNotUTF8) {
			return 0, hookio.Fail("comment-policy.md を UTF-8 として読めない")
		}
		if err != nil {
			return 0, nil
		}
		policy = read
	}
	added, err := AddedText(input)
	if err != nil {
		return 0, err
	}
	flagged := append(brokenRules(added, path), SuspiciousLines(added, writtenText(input), path)...)
	text := "コードを編集しています。コメントは壊れる理由（1行100字・番号なし）とツールの指示だけ。\n\n" + policy
	if len(flagged) > 0 {
		if len(flagged) > 10 {
			flagged = flagged[:10]
		}
		lines := make([]string, len(flagged))
		for i, f := range flagged {
			lines[i] = fmt.Sprintf("- %s: %s", f.Kind, f.Body)
		}
		text += "\n\n警告: 書き込む内容の次のコメントは、決まりに合わない。消すのが最初の直し方で、残してよいのは知らずに直すと壊れる理由だけ（1行・100字まで）。" +
			"名前やテストの名前で分かること・文書の番号は、コメントには残さない。\n" + strings.Join(lines, "\n")
	}
	return 0, hookio.Print(stdout, hookio.Context(text))
}

//declscope:core

package check

import (
	"regexp"
	"slices"
	"strings"
)

const (
	excerptErrors = 15
	excerptTail   = 10
	excerptWidth  = 300
	lastLogError  = "##[error]"
)

var (
	logColumns = regexp.MustCompile(`^(?:[^\t]*\t[^\t]*\t)?\x{FEFF}?\d{4}-\d\d-\d\dT[\d:.]+Z ?`)
	colorCodes = regexp.MustCompile(`(?:\x1b|\^\[)\[[0-9;?]*[A-Za-z]`)
	errorLine  = regexp.MustCompile(`[✗✘×]|\bFAIL\b|error TS\d+|##\[error\]|::error |(?:^|: )error:|Assertion\w*Error|^panic:|_test\.go:\d+:`)
	placeLine  = regexp.MustCompile(`^\s*[\p{L}\p{N}_./\-]+\.\w+:\d+`)
)

// WHY: 出力の末尾1行だけでは落ちたテストの名が次の依頼文に届かない。誤りらしい行と末尾を残す
func Excerpt(out string) string {
	return excerptBy(out, errorLine.MatchString)
}

// WHY: lint の違反は「ファイル:行: 文」だけの行で出る。共通の抜粋を広げると設定の無いループの記録が変わる
func ruleExcerpt(out string) string {
	return excerptBy(out, func(l string) bool { return errorLine.MatchString(l) || placeLine.MatchString(l) })
}

func excerptBy(out string, telling func(string) bool) string {
	var lines []string
	for _, l := range strings.Split(out, "\n") {
		l = strings.TrimRight(colorCodes.ReplaceAllString(logColumns.ReplaceAllString(l, ""), ""), " \r")
		if r := []rune(l); len(r) > excerptWidth {
			l = string(r[:excerptWidth])
		}
		if l != "" {
			lines = append(lines, l)
		}
	}
	for i := len(lines) - 1; i >= 0; i-- {
		if strings.HasPrefix(lines[i], lastLogError) {
			lines = lines[:i+1]
			break
		}
	}
	tail := max(0, len(lines)-excerptTail)
	var found []string
	for _, l := range lines[:tail] {
		if len(found) < excerptErrors && telling(l) && !slices.Contains(found, l) {
			found = append(found, l)
		}
	}
	return strings.Join(append(found, lines[tail:]...), "\n")
}

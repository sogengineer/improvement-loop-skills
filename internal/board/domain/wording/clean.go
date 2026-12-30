//declscope:core

package wording

import (
	"regexp"
	"slices"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

// WHY: 通しの試験の画面の記号の型より狭くすると、パスやハッシュが画面に出る
var cleanSymbol = regexp.MustCompile("`|[A-Za-z0-9_-]+/[A-Za-z0-9_./-]+|[A-Za-z0-9_-]*\\.(go|tsx?|py|json|md|yaml|yml|sh)\\b|\\b[0-9a-f]{7,}\\b")

var cleanBrackets = regexp.MustCompile(`（[^（）()]*）|\([^（）()]*\)`)

var Untitled = message.New("題の無いもの", "Untitled")

// WHY: 斜線のある英語の言い回しはパスでないので残す。文末の . は型が一緒に拾う
func symbol(found string) bool {
	return !slices.Contains([]string{"and/or", "yes/no", "input/output"}, strings.ToLower(strings.TrimRight(found, ".")))
}

// WHY: reply の plain.go は差し戻し用で WebRTC のような語も当てるが、ここは断る先が無く消しすぎる
func Clean(text string, l message.Language) string {
	text = cleanBrackets.ReplaceAllStringFunc(text, func(part string) string {
		if slices.ContainsFunc(cleanSymbol.FindAllString(part, -1), symbol) {
			return ""
		}
		return part
	})
	// WHY: 置き換えで語の境目が変わり新しく記号に当たる。残す語があるので「当たる間」では終わらない
	for before := ""; before != text; {
		before, text = text, cleanSymbol.ReplaceAllStringFunc(text, func(found string) string {
			if symbol(found) {
				return "…"
			}
			return found
		})
	}
	if text = strings.TrimSpace(text); text == "" {
		return Untitled.In(l)
	}
	return text
}

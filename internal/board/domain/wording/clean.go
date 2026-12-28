//declscope:core

package wording

import (
	"regexp"
	"strings"
)

// WHY: 通しの試験の画面の記号の型より狭くすると、パスやハッシュが画面に出る
var cleanSymbol = regexp.MustCompile("`|[A-Za-z0-9_-]+/[A-Za-z0-9_./-]+|[A-Za-z0-9_-]*\\.(go|tsx?|py|json|md|yaml|yml|sh)\\b|\\b[0-9a-f]{7,}\\b")

var cleanBrackets = regexp.MustCompile(`（[^（）()]*）|\([^（）()]*\)`)

const Untitled = "題の無いもの"

// WHY: reply の plain.go は差し戻し用で WebRTC のような語も当てるが、ここは断る先が無く消しすぎる
func Clean(text string) string {
	text = cleanBrackets.ReplaceAllStringFunc(text, func(part string) string {
		if cleanSymbol.MatchString(part) {
			return ""
		}
		return part
	})
	// WHY: 置き換えで語の境目が変わり、新しく記号に当たることがある
	for cleanSymbol.MatchString(text) {
		text = cleanSymbol.ReplaceAllString(text, "…")
	}
	if text = strings.TrimSpace(text); text == "" {
		return Untitled
	}
	return text
}

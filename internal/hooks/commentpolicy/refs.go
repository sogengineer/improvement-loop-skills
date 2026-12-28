//declscope:core

package commentpolicy

import (
	"regexp"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/hooks/hookio"
)

var (
	// WHY: Go の lint は別のモジュールで共有できないので、直すときは lint の側と、両方が読む見本も直す
	refSkipped = regexp.MustCompile(strings.Join([]string{
		`https?://[A-Za-z0-9._~:/?#@!$&*+,;=%'-]+|\b[0-9]{1,3}(?:\.[0-9]{1,3}){3}\b`,
		`(?i:\b[a-z][a-z-]*[a-z](?:\s+|\s*の版\s*)v?[0-9]+(?:\.[0-9]+)+)`,
		`決定\s*(?:ID|OK|NG)\b`,
	}, "|"))
	notRefWords = regexp.MustCompile(`(?i)(決定\s*)?\b(?:utf|sha|iso|base|rfc|main|go|arm|amd|x86|http|impl|check|review|design|accept|publish|intake|retro)-[0-9]+`)
	documentRef = regexp.MustCompile(strings.Join([]string{
		`決定\s*(?:[A-Z]{1,3}[0-9]*(?:$|[^A-Za-z0-9_])|[a-z][a-z_-]*-[0-9])`,
		`(?:決定|指摘|PR|Issue)\s*[0-9]+(?:\s*$|\s*[^0-9\s件つ個本回%枚通人])|指摘\s*[（(]\s*[0-9]+\s*番`,
		`[（(]\s*(?:決定\s*)?[a-z][a-z_-]{2,}[a-z_]-[0-9]+(?:\s*[、,・]\s*(?:決定\s*)?[a-z][a-z_-]{2,}[a-z_]-[0-9]+)*\s*[）)]`,
		`\b(?:core-|issues/|ADR[- ]?)[0-9]+`,
		`\b[PTF]-[A-Z][A-Z0-9]*-[0-9]+`,
		`(?:設計書|仕様書|文書|契約)\s*の?\s*[0-9]+(?:\.[0-9]+)+`,
		`(?:設計書|仕様書)\s*の?\s*[0-9]+(?:\s*$|\s*[^0-9\s.件つ個本回%枚通])`,
		`(?:設計書|契約|要件定義書)の節\s*[0-9]`,
		`[0-9]+\s*章|§\s*[0-9]`,
		`(?:受け入れの条件|受け入れ|要件|要求)\s*[A-Z]{1,3}-?[0-9]+|\b(?:AC|REQ)-?[0-9]+|(?:要件|要求)\s*[a-z](?:$|[^A-Za-z0-9_])`,
		`(?:^|[^A-Za-z0-9&/\[])#[1-9][0-9]*(?:$|[^A-Za-z0-9])`,
		`(?:段階|波|フェーズ)\s*[0-9]+|第\s*[0-9]+\s*周`,
		`版\s*[0-9]+\.[0-9]+|\bv?[0-9]+\.[0-9]+\.[0-9]+`,
		`反例\s*[A-Z](?:$|[^A-Za-z])`,
	}, "|"))
)

func findDocumentRef(text string) string {
	text = strings.Map(func(r rune) rune {
		if r == '＃' || r >= '０' && r <= '９' || r >= 'Ａ' && r <= 'Ｚ' || r >= 'ａ' && r <= 'ｚ' {
			return r - ('！' - '!')
		}
		return r
	}, text)
	// WHY: 住所や道具の版を先に外さないと、下の番号の式がその一部に当たる
	text = notRefWords.ReplaceAllStringFunc(refSkipped.ReplaceAllString(text, "_"), func(m string) string {
		if strings.HasPrefix(m, "決定") {
			return m
		}
		return "_"
	})
	return hookio.Strip(documentRef.FindString(text))
}

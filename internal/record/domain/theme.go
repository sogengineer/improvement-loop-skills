package domain

import (
	"strconv"
	"strings"
)

// WHY: スライスの id がこの頭を持つと、main の取り込みのレーンと取り違える
const ThemeMainPrefix = "main-"

const ThemeMainImplementTries = 1

func ThemeOf(lane string) string {
	parts := strings.Split(lane, "/")
	if len(parts) < 2 || !themeRoundPart(parts[0]) || parts[1] == "" {
		return ""
	}
	return parts[0] + "/" + parts[1]
}

func themeRoundPart(s string) bool {
	n, err := strconv.Atoi(strings.TrimPrefix(s, "r"))
	return strings.HasPrefix(s, "r") && err == nil && n > 0
}

// WHY: マージ後の main の取り込みのレーンか。テーマが閉じた後に開くので、テーマの閉じに巻き込まない
func ThemeMainLane(lane string) bool {
	parts := strings.Split(lane, "/")
	return len(parts) == 3 && ThemeOf(lane) != "" && strings.HasPrefix(parts[2], ThemeMainPrefix)
}

type ThemeUse struct {
	tries  int
	ranFor Span
	tokens int64
}

func NewThemeUse(tries int, ranFor Span, tokens int64) ThemeUse {
	return ThemeUse{tries: tries, ranFor: ranFor, tokens: tokens}
}

func (u ThemeUse) Tries() int    { return u.tries }
func (u ThemeUse) RanFor() Span  { return u.ranFor }
func (u ThemeUse) Tokens() int64 { return u.tokens }

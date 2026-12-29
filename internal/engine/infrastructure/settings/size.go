package settings

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

const sizeMinFree = "20GB"

var sizeText = regexp.MustCompile(`(?i)^(\d+(?:\.\d+)?) ?([KMGT]?B)$`)

//declscope:shared
func sizeOf(written any) (int64, error) {
	text := fmt.Sprint(written)
	switch written {
	case nil:
		text = sizeMinFree
	case uint64(0):
		text = "0B"
	}
	if m := sizeText.FindStringSubmatch(text); m != nil {
		n, err := strconv.ParseFloat(m[1], 64)
		size := n * math.Pow10(3*strings.IndexByte("BKMGT", strings.ToUpper(m[2])[0]))
		if err == nil && size < math.MaxInt64 {
			return int64(size), nil
		}
	}
	return 0, message.Errorf("harness.min-free-space は 50GB のように単位まで書く（%v は使えない。単位は B・KB・MB・GB・TB。測らないなら 0。書かなければ %s）",
		"Write harness.min-free-space with a unit, like 50GB (%v cannot be used; units: B, KB, MB, GB, TB; 0 to skip the check; default: %s)", written, sizeMinFree)
}

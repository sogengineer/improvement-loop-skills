package brief

import (
	"fmt"
	"regexp"
	"strings"
)

var (
	layoutSectionPattern = regexp.MustCompile(`(?s)\{\{([#^])(\w+)\}\}\n?(.*?)\{\{/(\w+)\}\}\n?`)
	layoutSlotPattern    = regexp.MustCompile(`\{\{(\w+)\}\}`)
)

// WHY: 節、値の順に1回ずつ差し込む。繰り返すと、値の中の {{ }} まで差し込み口として読まれる
//
//declscope:shared
func layoutFillSlots(template string, values map[string]string) (string, error) {
	var failure error
	expanded := layoutSectionPattern.ReplaceAllStringFunc(template, func(block string) string {
		parts := layoutSectionPattern.FindStringSubmatch(block)
		name, body := parts[2], parts[3]
		if parts[4] != name {
			failure = fmt.Errorf("節 %s が %s で閉じている", name, parts[4])
			return ""
		}
		if _, known := values[name]; !known {
			failure = fmt.Errorf("知らない差し込み口 %s", name)
			return ""
		}
		if (strings.TrimSpace(values[name]) == "") != (parts[1] == "^") {
			return ""
		}
		return body
	})
	if failure != nil {
		return "", failure
	}
	filled := layoutSlotPattern.ReplaceAllStringFunc(expanded, func(slot string) string {
		name := layoutSlotPattern.FindStringSubmatch(slot)[1]
		value, known := values[name]
		if !known {
			failure = fmt.Errorf("知らない差し込み口 %s", name)
		}
		return value
	})
	if failure != nil {
		return "", failure
	}
	return filled, nil
}

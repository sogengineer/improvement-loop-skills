package marks

import "strings"

func Check(text string) bool {
	return strings.Contains(text, "loop-result")
}

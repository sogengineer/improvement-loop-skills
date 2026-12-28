package sample

import "strings"

//declscope:shared
func normalizeEmail(s string) string { return strings.ToLower(s) }

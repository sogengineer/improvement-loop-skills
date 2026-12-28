package sample

//declscope:private
func normalizeEmail(s string) string { return s }

func EmailOf(s string) string { return normalizeEmail(s) }

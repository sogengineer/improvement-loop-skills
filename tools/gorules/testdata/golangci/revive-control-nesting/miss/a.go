package sample

func Flat(a, b bool) int {
	if a {
		if b {
			return 1
		}
	}
	return 0
}

package application

func Total(xs []int) int {
	result := 0
	for _, item := range xs {
		result += item
	}
	return result
}

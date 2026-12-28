package sample

func Walk(xs []int) int {
	n := 0
	for stage, card := range xs {
		n += stage + card
	}
loop:
	for {
		break loop
	}
core:
	for {
		break core
	}
	return n
}

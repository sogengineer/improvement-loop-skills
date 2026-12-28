package sample

func NolintShape() int {
	return 4 //nolint:errcheck // WHY: 上の理由
}

package sample

func NolintOverBudget() int {
	return 7 //nolint:gocritic // WHY: 予算が無い
}

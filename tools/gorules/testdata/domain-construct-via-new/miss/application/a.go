package application

import "sample/domain"

type Local struct{ N int }

func Make() (domain.Theme, Local) { return domain.NewTheme("a"), Local{N: 1} }

func Take(t domain.Theme) domain.Theme { return t }

func Absent() *domain.Theme {
	var t *domain.Theme
	return t
}

func Built() domain.Theme {
	var t = domain.NewTheme("b")
	return t
}

func Collect() []domain.Theme {
	out := make([]domain.Theme, 0, 4)
	return append(out, domain.NewTheme("c"))
}

func Pair() (domain.Theme, error) { return domain.NewTheme("p"), nil }

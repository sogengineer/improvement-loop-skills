package application

import "sample/domain"

func Named() (t domain.Theme) { return }

func FromArray() domain.Theme {
	var a [1]domain.Theme
	return a[0]
}

func FromMake(n int) domain.Theme { return make([]domain.Theme, n)[0] }

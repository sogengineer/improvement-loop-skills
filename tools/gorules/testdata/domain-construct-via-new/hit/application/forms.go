package application

import "sample/domain"

type shadow domain.Theme

func ViaConversion() domain.Theme { return domain.Theme(shadow{}) }

func ViaNew() *domain.Theme { return new(domain.Theme) }

func ViaVar() domain.Theme {
	var t domain.Theme
	return t
}

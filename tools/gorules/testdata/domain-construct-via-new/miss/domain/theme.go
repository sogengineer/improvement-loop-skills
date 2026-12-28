package domain

type Theme struct{ name string }

func NewTheme(name string) Theme { return Theme{name: name} }

func (t Theme) Name() string { return t.name }

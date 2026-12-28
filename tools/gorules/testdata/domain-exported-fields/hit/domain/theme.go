package domain

type Theme struct {
	Name  string
	score int
}

func NewTheme(name string) Theme { return Theme{Name: name} }

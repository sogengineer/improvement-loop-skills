package domain

type Theme struct {
	name  string
	score int
}

func NewTheme(name string) Theme { return Theme{name: name} }

func (t Theme) Name() string { return t.name }

type Rank int

type Reader interface{ Read() string }

type label string

type Labeled struct {
	label
	id int
}

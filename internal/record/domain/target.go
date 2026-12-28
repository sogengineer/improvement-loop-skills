package domain

type Target struct {
	theme string
	slice string
}

func NewTarget(theme, slice string) Target {
	return Target{theme: theme, slice: slice}
}

func (t Target) Theme() string { return t.theme }
func (t Target) Slice() string { return t.slice }

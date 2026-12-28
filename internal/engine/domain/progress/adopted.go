package progress

// WHY: 古い記録には branch が無いので、空を許す
type Adopted struct {
	theme  string
	source string
	branch string
}

const adoptedHuman = "human"

func NewAdopted(theme, source string) Adopted {
	return Adopted{theme: theme, source: source}
}

func (a Adopted) WithBranch(branch string) Adopted {
	a.branch = branch
	return a
}

func (a Adopted) Theme() string  { return a.theme }
func (a Adopted) Human() bool    { return a.source == adoptedHuman }
func (a Adopted) Branch() string { return a.branch }

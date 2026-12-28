package domain

type Name string

type Titled struct {
	Name
	id int
}

type Starred struct{ *Titled }

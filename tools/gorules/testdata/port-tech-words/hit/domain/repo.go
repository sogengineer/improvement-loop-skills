package domain

type Repo interface {
	Insert(v string) error
	Update(v string) error
}

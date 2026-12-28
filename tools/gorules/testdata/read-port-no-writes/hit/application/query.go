package application

type Query interface {
	Load(id string) (string, error)
	Append(id string) error
}

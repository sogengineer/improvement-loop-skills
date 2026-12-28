package application

type Store interface {
	Append(entry string) error
}

func Apply(s Store, entry string) error {
	return s.Append(entry)
}

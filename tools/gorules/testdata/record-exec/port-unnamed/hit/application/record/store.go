package record

type Store interface {
	Append(entry string) error
}

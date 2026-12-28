package application

type Lock interface {
	Acquire() error
	Release()
}

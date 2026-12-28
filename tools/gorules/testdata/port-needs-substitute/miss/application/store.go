package application

type Store interface{ Save(name string) error }

type memStore struct{}

func (memStore) Save(name string) error { return nil }

type Clock func() string

type Marker interface{}

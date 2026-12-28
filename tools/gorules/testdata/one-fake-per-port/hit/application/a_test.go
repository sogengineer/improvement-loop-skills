package application

type fakeStore struct{}

func (fakeStore) Save(name string) error { return nil }

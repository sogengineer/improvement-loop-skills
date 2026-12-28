package application

type fakeStore struct{ err error }

func (f fakeStore) Save(name string) error { return f.err }

package application

type stubStore struct{ err error }

func (s stubStore) Save(name string) error { return s.err }

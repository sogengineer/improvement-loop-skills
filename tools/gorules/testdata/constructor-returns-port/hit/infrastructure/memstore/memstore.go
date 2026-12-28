package memstore

type memStore struct{}

func (s memStore) Save(name string) error { return nil }

func NewMemStore() memStore { return memStore{} }

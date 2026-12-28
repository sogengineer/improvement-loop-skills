package filestore

type FileStore struct{}

func (s *FileStore) Save(name string) error { return nil }

func NewFileStore() *FileStore { return &FileStore{} }

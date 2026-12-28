package filestore

import "sample/application"

type fileStore struct{}

func (s *fileStore) Save(name string) error { return nil }

type Options struct{ Dir string }

func NewOptions() Options { return Options{} }

func NewFileStore() application.Store { return &fileStore{} }

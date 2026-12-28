package application

type Store interface{ Save(name string) error }

type Reader interface{ Load(name string) (string, error) }

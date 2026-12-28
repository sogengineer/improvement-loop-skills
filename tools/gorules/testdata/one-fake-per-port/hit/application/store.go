package application

type Store interface{ Save(name string) error }

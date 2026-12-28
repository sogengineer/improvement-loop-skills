package application

type FileStore interface{ SaveToDatabase(v string) error }

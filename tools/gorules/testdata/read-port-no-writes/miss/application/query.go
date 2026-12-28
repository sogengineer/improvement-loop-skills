package application

type Query interface{ Load(id string) (string, error) }

type Writer interface{ Append(id string) error }

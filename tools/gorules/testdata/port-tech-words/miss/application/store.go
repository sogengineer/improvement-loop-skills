package application

type Store interface {
	Save(v string) error
	Append(v string) error
}

type Fetcher func() string

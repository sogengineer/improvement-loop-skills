package file

import "sample/application"

type Store struct{}

func (Store) Save() error { return nil }

var Port application.Store = Store{}

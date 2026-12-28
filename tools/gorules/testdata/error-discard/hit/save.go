package sample

import "errors"

func save() error { return errors.New("x") }

func parse() (int, error) { return 0, save() }

var _ = save()

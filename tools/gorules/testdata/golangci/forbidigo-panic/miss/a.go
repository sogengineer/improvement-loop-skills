package sample

import "errors"

func Fail() error { return errors.New("x") }

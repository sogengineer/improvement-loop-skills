package sample

import "errors"

var ErrMissing = errors.New("missing")

func IsMissing() bool {
	err := load()
	return err == ErrMissing
}

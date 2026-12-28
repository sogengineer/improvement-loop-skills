package sample

import "errors"

var ErrMissing = errors.New("missing")

func IsMissing() bool {
	return errors.Is(load(), ErrMissing)
}

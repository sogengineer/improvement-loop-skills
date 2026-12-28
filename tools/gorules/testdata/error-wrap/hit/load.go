package sample

import (
	"errors"
	"fmt"
)

var ErrGone = errors.New("gone")

func load() error {
	return fmt.Errorf("%s", ErrGone)
}

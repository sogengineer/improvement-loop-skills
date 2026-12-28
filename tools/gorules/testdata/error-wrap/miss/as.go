package sample

import (
	"errors"
	"os"
)

func As() bool {
	var target *os.PathError
	return errors.As(load(), &target)
}

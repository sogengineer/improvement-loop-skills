package sample

import (
	"errors"
	"fmt"
)

func SprintfVar() error {
	s := fmt.Sprintf("a: %v", load())
	return errors.New(s)
}

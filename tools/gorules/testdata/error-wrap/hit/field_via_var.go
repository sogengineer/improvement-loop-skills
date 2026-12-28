package sample

import (
	"errors"
	"fmt"
	"os"
)

func FieldViaVar() error {
	var pathErr *os.PathError
	if err := load(); errors.As(err, &pathErr) {
		msg := pathErr.Err.Error()
		return fmt.Errorf("open: %s", msg)
	}
	return nil
}

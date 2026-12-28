package sample

import (
	"errors"
	"os"
)

func FieldRebuild() error {
	var pathErr *os.PathError
	if err := load(); errors.As(err, &pathErr) {
		return errors.New(pathErr.Err.Error())
	}
	return nil
}

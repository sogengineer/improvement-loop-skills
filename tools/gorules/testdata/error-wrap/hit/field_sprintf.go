package sample

import (
	"errors"
	"fmt"
	"os"
)

func FieldSprintf() error {
	var pathErr *os.PathError
	if err := load(); errors.As(err, &pathErr) {
		return fmt.Errorf("open: %s", pathErr.Err.Error())
	}
	return nil
}

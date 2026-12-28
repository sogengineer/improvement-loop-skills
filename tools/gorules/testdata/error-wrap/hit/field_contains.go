package sample

import (
	"errors"
	"os"
	"strings"
)

func FieldContains() bool {
	var pathErr *os.PathError
	return errors.As(load(), &pathErr) && strings.Contains(pathErr.Err.Error(), "denied")
}

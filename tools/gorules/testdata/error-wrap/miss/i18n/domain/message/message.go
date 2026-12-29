package message

import "fmt"

func Errorf(ja, en string, args ...any) error {
	_ = en
	return fmt.Errorf(ja, args...)
}

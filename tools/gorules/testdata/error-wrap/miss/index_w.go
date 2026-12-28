package sample

import "fmt"

func IndexW() error {
	return fmt.Errorf("a: %[1]w", load())
}

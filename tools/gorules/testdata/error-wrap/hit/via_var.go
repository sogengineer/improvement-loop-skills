package sample

import "fmt"

func ViaVar() error {
	err := load()
	msg := err.Error()
	return fmt.Errorf("a: %s", msg)
}

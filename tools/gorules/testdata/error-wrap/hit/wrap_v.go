package sample

import "fmt"

func WrapV() error {
	if err := load(); err != nil {
		return fmt.Errorf("load: %v", err)
	}
	return nil
}

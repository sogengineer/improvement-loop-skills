package sample

import "fmt"

func WrapW() error {
	if err := load(); err != nil {
		return fmt.Errorf("load: %w", err)
	}
	return nil
}

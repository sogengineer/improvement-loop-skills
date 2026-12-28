package sample

import "errors"

func Rebuild() error {
	if err := load(); err != nil {
		return errors.New(err.Error())
	}
	return nil
}

package sample

import "os"

func CommaOk() bool {
	if err := save(); err != nil {
		var target *os.PathError
		return target != nil
	}
	var v any = save
	_, ok := v.(func() error)
	return ok
}

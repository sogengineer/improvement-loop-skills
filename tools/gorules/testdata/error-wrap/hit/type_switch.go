package sample

import "os"

func TypeSwitch() bool {
	switch load().(type) {
	case *os.PathError:
		return true
	}
	return false
}

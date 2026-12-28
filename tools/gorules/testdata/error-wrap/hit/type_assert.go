package sample

import "os"

func TypeAssert() bool {
	_, ok := load().(*os.PathError)
	return ok
}

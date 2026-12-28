package sample

import "go/build"

func Switch(goos string) {
	ctx := &build.Default
	ctx.GOOS = goos
}

func Assign(goos string) {
	build.Default.GOOS = goos
}

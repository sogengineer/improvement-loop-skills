//go:build !darwin

//declscope:core

package windowframe

import "unsafe"

func Restore(unsafe.Pointer, string) {}

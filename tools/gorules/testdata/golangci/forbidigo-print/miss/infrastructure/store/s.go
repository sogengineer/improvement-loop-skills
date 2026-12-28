package store

import (
	f "fmt"
	o "os"
)

func Dump(v int) { f.Fprintln(o.Stdout, v) }

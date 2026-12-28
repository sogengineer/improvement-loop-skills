package domain

import (
	f "fmt"
	o "os"
)

func AliasOut(v int) {
	f.Println(v)
	_ = o.Stderr
}

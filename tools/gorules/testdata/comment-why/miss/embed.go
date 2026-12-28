package sample

import "embed"

//go:embed embed.go
var embedded embed.FS

func Embedded() embed.FS { return embedded }

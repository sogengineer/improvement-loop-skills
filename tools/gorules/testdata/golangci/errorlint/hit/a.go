package sample

import "io"

func Done(err error) bool { return err == io.EOF }

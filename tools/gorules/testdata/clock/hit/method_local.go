package sample

import "time"

func MethodLocal(at time.Time) time.Time { return at.Local() }

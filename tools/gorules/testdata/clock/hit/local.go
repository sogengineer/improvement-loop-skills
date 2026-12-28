package sample

import "time"

func Local(at time.Time) time.Time { return at.In(time.Local) }

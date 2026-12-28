package sample

import "time"

var clock = time.Now

func Read() time.Time { return clock() }

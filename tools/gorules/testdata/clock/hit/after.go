package sample

import "time"

func After() time.Time { return <-time.After(0) }

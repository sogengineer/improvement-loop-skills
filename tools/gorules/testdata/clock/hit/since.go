package sample

import "time"

func Age(at time.Time) time.Duration { return time.Since(at) }

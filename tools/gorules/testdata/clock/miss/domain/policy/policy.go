package policy

import "time"

func Expired(now, at time.Time) bool { return now.After(at.In(time.UTC)) }

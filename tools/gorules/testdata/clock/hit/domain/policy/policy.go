package policy

import "time"

func Expired(at time.Time) bool { return time.Now().After(at) }

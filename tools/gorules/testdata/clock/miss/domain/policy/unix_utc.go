package policy

import "time"

func Stamp(s int64) time.Time { return time.Unix(s, 0).UTC() }

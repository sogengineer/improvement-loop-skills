package sample

import "time"

func Unix(s int64) string { return time.Unix(s, 0).Format(time.RFC3339) }

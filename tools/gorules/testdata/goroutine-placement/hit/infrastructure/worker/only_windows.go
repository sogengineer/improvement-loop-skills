package worker

import "time"

func LaterWindows(f func()) { time.AfterFunc(time.Second, f) }

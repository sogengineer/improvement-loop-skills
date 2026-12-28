package sample

import "time"

func LoadLocal() (*time.Location, error) { return time.LoadLocation("Local") }

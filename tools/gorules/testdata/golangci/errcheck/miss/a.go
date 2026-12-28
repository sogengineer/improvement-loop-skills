package sample

import "os"

func Remove(p string) error { return os.Remove(p) }

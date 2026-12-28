package sample

import (
	"os"
	"path/filepath"
)

func Abs(p string) string {
	abs, _ := filepath.Abs(p)
	_, _ = os.CreateTemp(abs, "x")
	return abs
}

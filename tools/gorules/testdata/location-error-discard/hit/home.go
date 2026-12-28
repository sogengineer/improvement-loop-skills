package sample

import (
	"os"
	"path/filepath"
)

var home, _ = os.UserHomeDir()

func Cache() string {
	var wd string
	wd, _ = os.Getwd()
	return filepath.Join(home, wd)
}

package sample

import "os"

func Write(path string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	return f.Sync()
}

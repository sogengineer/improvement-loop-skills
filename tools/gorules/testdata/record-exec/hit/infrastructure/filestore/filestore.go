package filestore

import "os/exec"

type FileStore struct{}

func (FileStore) Append(entry string) error {
	return exec.Command("git", "add", entry).Run()
}

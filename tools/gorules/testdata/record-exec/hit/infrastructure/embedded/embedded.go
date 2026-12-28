package embedded

import "os/exec"

type base struct{}

func (base) Append(entry string) error { return exec.Command("git", "add", entry).Run() }

type FileStore struct{ base }

func (FileStore) Close() error { return nil }

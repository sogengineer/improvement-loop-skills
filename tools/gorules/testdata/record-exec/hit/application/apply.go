package application

import "os/exec"

type Store interface {
	Append(entry string) error
}

func Apply(s Store, entry string) error {
	if err := s.Append(entry); err != nil {
		return err
	}
	return push()
}

func push() error {
	return exec.Command("git", "push").Run()
}

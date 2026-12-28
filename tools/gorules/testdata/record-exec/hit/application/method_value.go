package application

import "os/exec"

func MethodValue(s Store) error {
	add := s.Append
	if err := add("x"); err != nil {
		return err
	}
	return exec.Command("git", "push").Run()
}

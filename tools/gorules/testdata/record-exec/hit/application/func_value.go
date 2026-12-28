package application

import "os/exec"

var FuncValue = func(s Store) error {
	if err := s.Append("x"); err != nil {
		return err
	}
	return exec.Command("git", "push").Run()
}

package application

import "os/exec"

func Generic[S Store](s S) error {
	if err := s.Append("x"); err != nil {
		return err
	}
	return exec.Command("git", "push").Run()
}

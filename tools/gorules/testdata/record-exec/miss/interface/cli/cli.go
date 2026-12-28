package cli

import (
	"os/exec"

	"sample/application"
)

func Run(s application.Store) error {
	if err := application.Apply(s, "x"); err != nil {
		return err
	}
	return exec.Command("git", "push").Run()
}

package application

import "os/exec"

func UnnamedIface(s Store) error {
	var i interface{ Append(entry string) error } = s
	if err := i.Append("x"); err != nil {
		return err
	}
	return exec.Command("git", "push").Run()
}

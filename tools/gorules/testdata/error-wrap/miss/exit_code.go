package sample

import (
	"errors"
	"fmt"
	"os"
)

func ExitCode() error {
	err := load()
	var pathErr *os.PathError
	if errors.As(err, &pathErr) {
		return fmt.Errorf("%s を %s で開けない（%d）: %w", pathErr.Path, pathErr.Op, len(pathErr.Path), err)
	}
	var exitErr *exitError
	if errors.As(err, &exitErr) {
		return fmt.Errorf("git が %d で終わった: %w", exitErr.ExitCode(), err)
	}
	return nil
}

type exitError struct{ code int }

func (e *exitError) Error() string { return "exit" }

func (e *exitError) ExitCode() int { return e.code }

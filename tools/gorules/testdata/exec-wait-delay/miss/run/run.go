package run

import (
	"context"
	"errors"
	"os/exec"
	"time"
)

type child struct {
	cmd *exec.Cmd
}

func Set(ctx context.Context) error {
	cmd := exec.CommandContext(ctx, "git", "push")
	cmd.WaitDelay = time.Second
	return finished(cmd.Run())
}

func Field(ctx context.Context) error {
	run := &child{}
	run.cmd = exec.CommandContext(ctx, "git", "push")
	run.cmd.Env, run.cmd.WaitDelay = nil, time.Second
	return finished(run.cmd.Run())
}

func finished(err error) error {
	if errors.Is(err, exec.ErrWaitDelay) {
		return nil
	}
	return err
}

func NoTimeLimit() error {
	return exec.Command("git", "status").Run()
}

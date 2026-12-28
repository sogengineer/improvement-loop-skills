package run

import (
	"context"
	"os/exec"
	"time"
)

func Direct(ctx context.Context) error {
	return exec.CommandContext(ctx, "git", "push").Run()
}

func Unset(ctx context.Context) error {
	cmd := exec.CommandContext(ctx, "git", "push")
	return cmd.Run()
}

func OtherCommand(ctx context.Context) error {
	cmd := exec.CommandContext(ctx, "git", "push")
	other := exec.Command("git", "fetch")
	other.WaitDelay = time.Second
	return cmd.Run()
}

var Package = func(ctx context.Context) error {
	var cmd = exec.CommandContext(ctx, "gh", "auth", "status")
	return cmd.Run()
}

package run

import (
	"context"
	"os/exec"
	"time"
)

func Unread(ctx context.Context) error {
	cmd := exec.CommandContext(ctx, "git", "push")
	cmd.WaitDelay = time.Second
	return cmd.Run()
}

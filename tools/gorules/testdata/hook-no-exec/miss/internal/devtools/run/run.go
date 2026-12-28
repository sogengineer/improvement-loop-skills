package run

import (
	"context"
	"os/exec"
)

func Version(ctx context.Context) error {
	return exec.CommandContext(ctx, "go", "version").Run()
}

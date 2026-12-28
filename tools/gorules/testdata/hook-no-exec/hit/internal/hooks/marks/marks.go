package marks

import (
	"context"
	"os/exec"
)

func Check(ctx context.Context) error {
	return exec.CommandContext(ctx, "loopctl", "check-reply").Run()
}

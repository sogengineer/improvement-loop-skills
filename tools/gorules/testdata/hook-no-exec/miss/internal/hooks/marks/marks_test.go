package marks

import (
	"context"
	"os/exec"
	"testing"
)

func TestBuilds(t *testing.T) {
	if err := exec.CommandContext(context.Background(), "go", "version").Run(); err != nil {
		t.Skip(err)
	}
}

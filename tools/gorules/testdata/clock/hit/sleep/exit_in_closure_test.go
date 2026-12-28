package sleep

import (
	"testing"
	"time"
)

func TestExitOnlyInAClosure(t *testing.T) {
	go func() {
		for {
			_ = func() bool { return true }
			time.Sleep(time.Millisecond)
		}
	}()
}

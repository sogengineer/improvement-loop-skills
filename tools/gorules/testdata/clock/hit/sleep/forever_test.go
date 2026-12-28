package sleep

import (
	"testing"
	"time"
)

func TestForeverWithoutExit(t *testing.T) {
	go func() {
		for {
			time.Sleep(time.Millisecond)
		}
	}()
}

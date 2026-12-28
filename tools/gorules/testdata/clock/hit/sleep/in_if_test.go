package sleep

import (
	"testing"
	"time"
)

func TestInIf(t *testing.T) {
	if t != nil {
		time.Sleep(time.Millisecond)
	}
}

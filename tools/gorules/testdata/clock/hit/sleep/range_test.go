package sleep

import (
	"testing"
	"time"
)

func TestRangeOnlyCountsSleeps(t *testing.T) {
	for range []int{1, 2} {
		time.Sleep(time.Millisecond)
	}
}

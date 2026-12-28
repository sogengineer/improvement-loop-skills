package sleep

import (
	"testing"
	"time"
)

func TestValue(t *testing.T) {
	nap := time.Sleep
	nap(0)
}

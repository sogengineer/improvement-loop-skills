package sleep

import (
	"testing"
	"time"
)

func TestInsideAFuncInALoop(t *testing.T) {
	for i := 0; i < 3; i++ {
		func() { time.Sleep(time.Millisecond) }()
	}
}

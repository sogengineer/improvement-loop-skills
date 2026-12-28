package wait

import (
	"testing"
	"time"
)

func until(ready func() bool) bool {
	for i := 0; i < 100; i++ {
		if ready() {
			return true
		}
		time.Sleep(time.Millisecond)
	}
	return false
}

func waitForever(ready func() bool) {
	for {
		if ready() {
			return
		}
		time.Sleep(time.Millisecond)
	}
}

func TestWaits(t *testing.T) {
	if !until(func() bool { return true }) {
		t.Fatal("待てない")
	}
	waitForever(func() bool { return true })
	for !until(func() bool { return true }) {
		time.Sleep(time.Millisecond)
	}
}

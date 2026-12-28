//declscope:core

package clock_test

import (
	"testing"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/devtools/checkplan/infrastructure/clock"
)

func TestNowIsTheWallClockAndMovesForward(t *testing.T) {
	first := clock.Now()
	if diff := time.Since(first); diff < 0 || diff > 2*time.Second {
		t.Fatalf("Now が今でない: %s", diff)
	}
	time.Sleep(5 * time.Millisecond)
	if !clock.Now().After(first) {
		t.Fatal("Now は進む")
	}
}

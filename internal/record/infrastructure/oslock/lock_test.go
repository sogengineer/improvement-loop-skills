//go:build unix

//declscope:namespace lock

package oslock_test

import (
	"errors"
	"path/filepath"
	"testing"

	"golang.org/x/sync/errgroup"

	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/oslock"
)

func TestLockLetsOnlyOneHolder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "runner.lock")
	first, err := oslock.TryLock(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := oslock.TryLock(path); !errors.Is(err, oslock.ErrLockHeld) {
		t.Fatalf("2つ目のランナーはロックを取れないはず: %v", err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	again, err := oslock.TryLock(path)
	if err != nil {
		t.Fatalf("外した後は取れるはず: %v", err)
	}
	if err := again.Close(); err != nil {
		t.Fatal(err)
	}
}

// WHY: 画面と再開は起きかけのランナーを何度も見る。見ただけで取れなくなると、ランナーが起きずに終わる
func TestLockIsTakenWhileOthersOnlyLook(t *testing.T) {
	path := filepath.Join(t.TempDir(), "runner.lock")
	done := make(chan struct{})
	var looking errgroup.Group
	looking.SetLimit(4)
	for i := 0; i < 4; i++ {
		looking.Go(func() error {
			for {
				select {
				case <-done:
					return nil
				default:
					oslock.Held(path)
				}
			}
		})
	}
	defer func() {
		close(done)
		if err := looking.Wait(); err != nil {
			t.Error(err)
		}
	}()
	for i := 0; i < 300; i++ {
		lock, err := oslock.TryLock(path)
		if err != nil {
			t.Fatalf("%d 回目: 見ているだけの相手がいてロックを取れない: %v", i+1, err)
		}
		if err := lock.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

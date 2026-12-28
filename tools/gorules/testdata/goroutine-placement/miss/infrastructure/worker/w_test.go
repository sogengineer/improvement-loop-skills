package worker

import (
	"testing"

	"golang.org/x/sync/errgroup"
)

func TestStart(t *testing.T) {
	var g errgroup.Group
	g.Go(func() error { return nil })
	if err := g.Wait(); err != nil {
		t.Fatal(err)
	}
}

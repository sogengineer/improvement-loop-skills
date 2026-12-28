package worker

import (
	"context"
	"time"

	"golang.org/x/sync/errgroup"
)

func Start(ctx context.Context, fs []func() error) error {
	g, _ := errgroup.WithContext(ctx)
	g.SetLimit(2)
	for _, f := range fs {
		g.Go(f)
	}
	return g.Wait()
}

func Try(f func() error) (bool, error) {
	var g errgroup.Group
	started := g.TryGo(f)
	return started, g.Wait()
}

func Elapsed(d time.Duration) *time.Timer { return time.NewTimer(d) }

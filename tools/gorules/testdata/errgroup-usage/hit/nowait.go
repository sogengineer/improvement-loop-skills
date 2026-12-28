package sample

import (
	"context"

	"golang.org/x/sync/errgroup"
)

func NoWait(ctx context.Context, f func() error) {
	g, _ := errgroup.WithContext(ctx)
	g.Go(f)
}

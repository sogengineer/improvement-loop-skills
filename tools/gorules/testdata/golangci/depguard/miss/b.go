package sample

import (
	"context"

	"golang.org/x/sync/errgroup"
	"pgregory.net/rapid"
)

var _ = rapid.Bool

func Run(ctx context.Context) error {
	g, _ := errgroup.WithContext(ctx)
	return g.Wait()
}

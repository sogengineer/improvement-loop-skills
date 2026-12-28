package sample

import "golang.org/x/sync/errgroup"

func Fan(fs []func() error) error {
	var g errgroup.Group
	for _, f := range fs {
		g.Go(f)
	}
	return g.Wait()
}

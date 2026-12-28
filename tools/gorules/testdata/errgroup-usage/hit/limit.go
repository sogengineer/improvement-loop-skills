package sample

import "golang.org/x/sync/errgroup"

func Unlimited(fs []func() error) error {
	var g errgroup.Group
	g.SetLimit(-1)
	for _, f := range fs {
		g.Go(f)
	}
	return g.Wait()
}

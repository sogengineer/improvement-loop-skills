package application

import "golang.org/x/sync/errgroup"

func Start(f func() error) error {
	var g errgroup.Group
	g.Go(f)
	return g.Wait()
}

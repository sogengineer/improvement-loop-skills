package sample

import "golang.org/x/sync/errgroup"

func Deferred(f func() error) {
	var g errgroup.Group
	defer g.Wait()
	g.Go(f)
}

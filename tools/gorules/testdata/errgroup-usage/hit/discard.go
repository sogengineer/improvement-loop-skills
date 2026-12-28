package sample

import "golang.org/x/sync/errgroup"

func Discard(f func() error) {
	var g errgroup.Group
	g.Go(f)
	g.Wait()
}

package sample

import "golang.org/x/sync/errgroup"

func ClosureLoop(fs []func() error) error {
	var g errgroup.Group
	spawn := func(f func() error) { g.Go(f) }
	for _, f := range fs {
		spawn(f)
	}
	return g.Wait()
}

func MethodValue(fs []func() error) error {
	var g errgroup.Group
	spawn := g.Go
	for _, f := range fs {
		spawn(f)
	}
	return g.Wait()
}

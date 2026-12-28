package sample

import (
	"context"

	"golang.org/x/sync/errgroup"
)

func Fan(ctx context.Context, fs []func() error) error {
	g, _ := errgroup.WithContext(ctx)
	g.SetLimit(4)
	for _, f := range fs {
		g.Go(f)
	}
	return g.Wait()
}

func Single(f func() error) error {
	var g errgroup.Group
	g.Go(f)
	if err := g.Wait(); err != nil {
		return err
	}
	return nil
}

func BoundedClosure(fs []func() error) error {
	var g errgroup.Group
	g.SetLimit(2)
	spawn := func(f func() error) { g.Go(f) }
	for _, f := range fs {
		spawn(f)
	}
	return g.Wait()
}

func BoundedMethodValue(fs []func() error) error {
	var g errgroup.Group
	g.SetLimit(2)
	spawn := g.Go
	for _, f := range fs {
		spawn(f)
	}
	return g.Wait()
}

const workers = 3

func Named(jobs []func() error) error {
	var g errgroup.Group
	g.SetLimit(workers)
	for _, job := range jobs {
		g.Go(job)
	}
	return g.Wait()
}

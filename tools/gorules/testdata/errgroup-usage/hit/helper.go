package sample

import "golang.org/x/sync/errgroup"

func mk() *errgroup.Group { return new(errgroup.Group) }

func RunHelper(job func() error) {
	mk().Go(job)
}

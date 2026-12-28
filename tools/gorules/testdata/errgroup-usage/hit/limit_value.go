package sample

import "golang.org/x/sync/errgroup"

func RunLimit(jobs []func() error, n int) error {
	var g errgroup.Group
	n = -1
	g.SetLimit(n)
	for _, job := range jobs {
		g.Go(job)
	}
	return g.Wait()
}

func RunEscape(job func() error) {
	var g errgroup.Group
	g.Go(job)
	keep(&g)
}

func keep(*errgroup.Group) {}

func RunZero(job func() error) error {
	var g errgroup.Group
	g.SetLimit(0)
	for i := 0; i < 2; i++ {
		g.Go(job)
	}
	return g.Wait()
}

func RunLate(jobs []func() error) error {
	var g errgroup.Group
	for _, job := range jobs {
		g.Go(job)
	}
	g.SetLimit(2)
	return g.Wait()
}

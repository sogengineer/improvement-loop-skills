package sample

import "golang.org/x/sync/errgroup"

func fanOut(g *errgroup.Group, jobs []func() error) {
	for _, job := range jobs {
		g.Go(job)
	}
}

func RunParam(jobs []func() error) error {
	g := new(errgroup.Group)
	fanOut(g, jobs)
	return g.Wait()
}

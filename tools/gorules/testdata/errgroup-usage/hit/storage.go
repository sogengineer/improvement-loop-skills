package sample

import "golang.org/x/sync/errgroup"

type pool struct{ g errgroup.Group }

func (p *pool) Spawn(f func() error) { p.g.Go(f) }

type ptrPool struct{ g *errgroup.Group }

var shared errgroup.Group

func Global(f func() error) { shared.Go(f) }

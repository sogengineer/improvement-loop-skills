package sample

import "golang.org/x/sync/errgroup"

func NoVar(f func() error) {
	new(errgroup.Group).Go(f)
}

func NoVarLit(f func() error) {
	(&errgroup.Group{}).Go(f)
}

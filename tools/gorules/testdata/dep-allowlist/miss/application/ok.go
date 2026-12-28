package application

import (
	"context"
	"fmt"

	"golang.org/x/sync/errgroup"
	y "github.com/goccy/go-yaml"
	"golang.org/x/sys/unix"
	"mvdan.cc/sh/v3/syntax"
	"sample/domain"
)

func Run(ctx context.Context) error {
	var g errgroup.Group
	_ = y.Unmarshal
	_ = unix.Getpid
	_ = syntax.NewParser
	_ = domain.Name
	fmt.Println("ok")
	return g.Wait()
}

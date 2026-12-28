package sample

import "context"

func Run(name string, ctx context.Context) string { _ = ctx; return name }

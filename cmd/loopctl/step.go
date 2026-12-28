package main

import (
	"io"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/interface/stepcli"
)

//declscope:shared
func runStep(args []string, _ io.Reader, stdout, stderr io.Writer) int {
	return stepcli.Main(args, stdout, stderr)
}

package main

import (
	"io"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/interface/contractcli"
)

//declscope:shared
func runContract(args []string, _ io.Reader, stdout, stderr io.Writer) int {
	return contractcli.Main(args, stdout, stderr)
}

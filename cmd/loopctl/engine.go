//declscope:core

package main

import (
	"io"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/interface/enginecli"
)

func runStart(args []string, _ io.Reader, stdout, stderr io.Writer) int {
	return enginecli.Start(args, stdout, stderr)
}

func runStatus(args []string, _ io.Reader, stdout, stderr io.Writer) int {
	return enginecli.Status(args, stdout, stderr)
}

func runAnswer(args []string, _ io.Reader, stdout, stderr io.Writer) int {
	return enginecli.Answer(args, stdout, stderr)
}

func runSteer(args []string, _ io.Reader, stdout, stderr io.Writer) int {
	return enginecli.Steer(args, stdout, stderr)
}

func runMetrics(args []string, _ io.Reader, stdout, stderr io.Writer) int {
	return enginecli.Metrics(args, stdout, stderr)
}

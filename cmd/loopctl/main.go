//declscope:core

package main

import (
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/board/interface/boardcli"
	"github.com/sogengineer/improvement-loop-skills/internal/platform"
)

type command func(args []string, stdin io.Reader, stdout, stderr io.Writer) int

func commands() map[string]command {
	return map[string]command{
		"answer":   runAnswer,
		"board":    boardcli.Main,
		"contract": runContract,
		"dev":      runDev,
		"hook":     runHook,
		"metrics":  runMetrics,
		"runner":   runRunner,
		"start":    runStart,
		"status":   runStatus,
		"steer":    runSteer,
		"step":     runStep,
	}
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if err := platform.Current(); err != nil {
		say(stderr, err.Error())
		return 2
	}
	if len(args) == 0 {
		say(stderr, usage())
		return 2
	}
	c, ok := commands()[args[0]]
	if !ok {
		say(stderr, fmt.Sprintf("loopctl: 知らないサブコマンド %q\n%s", args[0], usage()))
		return 2
	}
	return c(args[1:], stdin, stdout, stderr)
}

func usage() string {
	table := commands()
	names := make([]string, 0, len(table))
	for name := range table {
		names = append(names, name)
	}
	sort.Strings(names)
	return "使い方: loopctl <サブコマンド> [引数]。サブコマンド: " + strings.Join(names, "・")
}

//declscope:shared
func say(w io.Writer, text string) {
	_, _ = fmt.Fprintln(w, text) // WHY: 標準エラーに書けないときは知らせる先が無く、終了コードで伝える
}

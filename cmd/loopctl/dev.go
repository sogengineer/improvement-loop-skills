//declscope:core

package main

import (
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/devtools/budget"
	"github.com/sogengineer/improvement-loop-skills/internal/devtools/checkplan"
	"github.com/sogengineer/improvement-loop-skills/internal/devtools/gen"
	"github.com/sogengineer/improvement-loop-skills/internal/devtools/ledger"
	"github.com/sogengineer/improvement-loop-skills/internal/devtools/lintrun"
	"github.com/sogengineer/improvement-loop-skills/internal/devtools/tlacheck"
)

type devCommand func(args []string, stdout, stderr io.Writer) int

func devCommands() map[string]devCommand {
	return map[string]devCommand{
		"budget":    budget.Main,
		"checkplan": checkplan.Main,
		"gen":       gen.Main,
		"ledger":    ledger.Main,
		"lintrun":   lintrun.Main,
		"tlacheck":  tlacheck.Main,
	}
}

func runDev(args []string, _ io.Reader, stdout, stderr io.Writer) int {
	table := devCommands()
	names := make([]string, 0, len(table))
	for name := range table {
		names = append(names, name)
	}
	sort.Strings(names)
	usage := "使い方: loopctl dev <道具> [引数]。道具: " + strings.Join(names, "・")
	if len(args) == 0 {
		say(stderr, usage)
		return 2
	}
	tool, ok := table[args[0]]
	if !ok {
		say(stderr, fmt.Sprintf("loopctl dev: 知らない道具 %q\n%s", args[0], usage))
		return 2
	}
	return tool(args[1:], stdout, stderr)
}

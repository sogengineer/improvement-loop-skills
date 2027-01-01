//declscope:core

package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/board/interface/boardcli"
	"github.com/sogengineer/improvement-loop-skills/internal/distribution/interface/distributioncli"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/infrastructure/locale"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/interface/terminal"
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
		"init":     distributioncli.Init,
		"metrics":  runMetrics,
		"request":  distributioncli.Request,
		"runner":   runRunner,
		"setup":    distributioncli.Setup,
		"start":    runStart,
		"status":   runStatus,
		"steer":    runSteer,
		"step":     runStep,
		"video":    boardcli.Video,
	}
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	var mismatch *platform.MismatchError
	if errors.As(platform.Current(), &mismatch) {
		terminal.New(stdout, stderr, locale.Detect()).Warn(mismatch.Text())
		return 2
	}
	if len(args) == 0 {
		terminal.New(stdout, stderr, locale.Detect()).Warn(usage())
		return 2
	}
	c, ok := commands()[args[0]]
	if !ok {
		terminal.New(stdout, stderr, locale.Detect()).Warn(message.New("loopctl: 知らないサブコマンド %q\n%s", "loopctl: unknown subcommand %q\n%s", args[0], usage()))
		return 2
	}
	args, code := distributioncli.Complete(args, stderr)
	if code != 0 {
		return code
	}
	return c(args[1:], stdin, stdout, stderr)
}

func usage() message.Text {
	table := commands()
	names := make([]string, 0, len(table))
	for name := range table {
		names = append(names, name)
	}
	sort.Strings(names)
	return message.New("使い方: loopctl <サブコマンド> [引数]。サブコマンド: %s。はじめて使うときは、対象のリポジトリで loopctl init",
		"Usage: loopctl <subcommand> [arguments]. Subcommands: %s. First time here? Run loopctl init in the target repository.", strings.Join(names, ", "))
}

func say(w io.Writer, text string) {
	_, _ = fmt.Fprintln(w, text) // WHY: 標準エラーに書けないときは知らせる先が無く、終了コードで伝える
}

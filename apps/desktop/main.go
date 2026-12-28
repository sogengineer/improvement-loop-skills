//declscope:core

package main

import (
	"context"
	_ "embed"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"

	"github.com/sogengineer/improvement-loop-skills/apps/desktop/application/wording"
	"github.com/sogengineer/improvement-loop-skills/apps/desktop/infrastructure/logfile"
	"github.com/sogengineer/improvement-loop-skills/apps/desktop/infrastructure/loopctl"
	"github.com/sogengineer/improvement-loop-skills/apps/desktop/infrastructure/ownercheck"
	"github.com/sogengineer/improvement-loop-skills/apps/desktop/infrastructure/shellenv"
	"github.com/sogengineer/improvement-loop-skills/apps/desktop/interface/desktop"
	"github.com/sogengineer/improvement-loop-skills/internal/board/application/pullflow"
	"github.com/sogengineer/improvement-loop-skills/internal/board/infrastructure/boardrecord"
	"github.com/sogengineer/improvement-loop-skills/internal/board/infrastructure/command"
	"github.com/sogengineer/improvement-loop-skills/internal/board/infrastructure/pullwrite"
	"github.com/sogengineer/improvement-loop-skills/internal/board/infrastructure/source"
	"github.com/sogengineer/improvement-loop-skills/internal/board/interface/boardhttp"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/clock"
)

//go:embed icon/menubar.png
var menubarIcon []byte

var (
	version        = "dev"
	loopctlVersion = ""
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	var log io.Writer = os.Stderr
	if file, err := logfile.Open(); err != nil {
		say(log, err)
	} else {
		defer func() {
			_ = file.Close() // WHY: 終わる直前で、直せる物が無い
		}()
		log = logfile.Stamped(file)
		// WHY: Finder から開くと標準エラーが捨てられ、落ちた理由が残らない
		if err := debug.SetCrashOutput(file, debug.CrashOptions{}); err != nil {
			say(log, err)
		}
	}
	exe, err := os.Executable()
	if err != nil {
		say(log, err)
		return 1
	}
	finder := &source.Finder{Log: log}
	locate := func() (string, error) { return loopctl.Locate(loopctlVersion) }
	github := &source.GitHub{}
	server := &boardhttp.Server{
		Loops: finder.List, Screen: filepath.Join(filepath.Dir(exe), "..", "Resources", "screen"),
		GitHub: github, Now: clock.Now, Log: log,
		SetApprove: source.SetApprove,
		Run: func(args ...string) int {
			path, err := locate()
			if err != nil {
				say(log, err)
				return -1
			}
			return command.Own{Path: path, Log: log}.Run(args...)
		},
	}
	server.Flow = &pullflow.Flow{
		GitHub: pullwrite.New(github, log), Record: boardrecord.New(), Theme: server.Held,
		Needed: source.ApproveNeeded, Now: clock.Now, Wait: clock.Wait,
		Confirm: func(ctx context.Context, count int) bool {
			if err := ownercheck.Ask(ctx, wording.ConfirmMerge(count)); err != nil {
				say(log, err)
				return false
			}
			return true
		},
	}
	err = desktop.Run(desktop.Config{
		Server: server, Finder: finder, Log: log, Version: version, Icon: menubarIcon,
		Hidden:      slices.Contains(args, "--hidden"),
		Environment: func(ctx context.Context) error { return shellenv.Apply(ctx, os.Getenv("SHELL")) },
		Loopctl: func() error {
			_, err := locate()
			return err
		},
	})
	if err != nil {
		say(log, err)
		return 1
	}
	return 0
}

func say(w io.Writer, err error) {
	_, _ = fmt.Fprintln(w, err) // WHY: 書けないときは知らせる先が無く、終了コードで伝える
}

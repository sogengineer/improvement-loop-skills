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
	"github.com/sogengineer/improvement-loop-skills/internal/board/infrastructure/makework"
	"github.com/sogengineer/improvement-loop-skills/internal/board/infrastructure/pullwrite"
	"github.com/sogengineer/improvement-loop-skills/internal/board/infrastructure/source"
	"github.com/sogengineer/improvement-loop-skills/internal/board/interface/boardhttp"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/clock"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/infrastructure/locale"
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
	// WHY: ログインシェルの環境を重ねた後に読むと、シェルの LC_ALL が OS の言語に勝つ
	language := locale.Detect()
	finder := &source.Finder{Log: log, Language: language}
	locate := func() (string, error) { return loopctl.Locate(loopctlVersion) }
	github := &source.GitHub{}
	server := &boardhttp.Server{
		Loops: finder.List, Screen: filepath.Join(filepath.Dir(exe), "..", "Resources", "screen"),
		GitHub: github, Now: clock.Now, Log: log, Language: language,
		SetApprove: source.SetApprove,
		Run: func(args ...string) int {
			path, err := locate()
			if err != nil {
				say(log, err)
				return -1
			}
			return command.Own{Path: path, Log: log, Language: language}.Run(args...)
		},
	}
	server.Studio = func() (*makework.Studio, error) {
		path, err := locate()
		if err != nil {
			return nil, err
		}
		return makework.NewStudio(path)
	}
	server.Flow = &pullflow.Flow{
		GitHub: pullwrite.New(github, log, language), Record: boardrecord.New(), Theme: server.Held,
		Needed: source.ApproveNeeded, Now: clock.Now, Wait: clock.Wait,
		Confirm: func(ctx context.Context, count int) bool {
			if err := ownercheck.Ask(ctx, wording.ConfirmMerge(count).In(language)); err != nil {
				say(log, err)
				return false
			}
			return true
		},
	}
	server.Video = &pullflow.VideoFlow{
		GitHub: pullwrite.NewVideo(github, log, language), Files: pullwrite.NewVideoFiles(), Wait: clock.Wait,
	}
	err = desktop.Run(desktop.Config{
		Server: server, Finder: finder, Log: log, Version: version, Icon: menubarIcon, Language: language,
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

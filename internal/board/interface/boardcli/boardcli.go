//declscope:core

package boardcli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardview"
	"github.com/sogengineer/improvement-loop-skills/internal/board/infrastructure/command"
	"github.com/sogengineer/improvement-loop-skills/internal/board/infrastructure/distbuild"
	"github.com/sogengineer/improvement-loop-skills/internal/board/infrastructure/source"
	"github.com/sogengineer/improvement-loop-skills/internal/board/interface/boardhttp"
	"github.com/sogengineer/improvement-loop-skills/internal/devtools/tlacheck/dockertarget"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/guardsettings"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/clock"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/settings"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/usercache"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/userdir"
)

const (
	exitOK    = 0
	exitError = 1
	exitUsage = 2

	defaultPort = 8777
	buildLimit  = 15 * time.Minute
	shownLines  = 20
)

func Main(args []string, _ io.Reader, stdout, stderr io.Writer) int {
	f := flag.NewFlagSet("board", flag.ContinueOnError)
	f.SetOutput(stderr)
	finder := &source.Finder{Log: stderr}
	absolute := func(into *[]string) func(string) error {
		return func(v string) error {
			path, err := filepath.Abs(v)
			*into = append(*into, path)
			return err
		}
	}
	f.Func("config", "config.yaml の場所（何回でも指定できる）", absolute(&finder.Configs))
	f.Func("loops", "ループのフォルダの親（何回でも指定できる。中の */config.yaml を読むたびに並べ直す）", absolute(&finder.Dirs))
	port := f.Int("port", defaultPort, "待ち受ける番号（0 は空いている番号）")
	printOnce := f.Bool("print", false, "画面のデータを1回出して終わる")
	screenOnly := f.Bool("screen", false, "画面を組み立てて、フォルダの場所を1行出して終わる（ほかの指定はできない）")
	usage := func() int {
		say(stderr, "使い方: loopctl board [--config <config.yaml> …] [--loops <フォルダ> …] [--port 8777｜--print｜--screen]")
		say(stderr, "どちらも無いときは、利用者の設定のファイル（~/.config/improvement-loop/board.json）の loops を使う")
		return exitUsage
	}
	if f.Parse(args) != nil || f.NArg() > 0 || (*screenOnly && f.NFlag() > 1) {
		return usage()
	}
	if *screenOnly {
		return printScreen(stdout, stderr)
	}
	if err := finder.Check(); errors.Is(err, source.ErrNoLoops) {
		return usage()
	} else if err != nil {
		say(stderr, err.Error())
		return exitError
	}
	server := &boardhttp.Server{Loops: finder.List, GitHub: &source.GitHub{}, Now: clock.Now, Log: stderr}
	show := func() error { return serve(server, finder.Configs, *port, stdout) }
	if *printOnce {
		show = func() error { return printView(server, stdout) }
	}
	if err := show(); err != nil {
		say(stderr, err.Error())
		return exitError
	}
	return exitOK
}

// WHY: アプリを入れる手順が出力をそのまま場所として読むので、知らせは標準エラーへ出す
func printScreen(stdout, stderr io.Writer) int {
	dir, err := screen(stderr)
	if err != nil {
		say(stderr, err.Error())
		return exitError
	}
	say(stdout, dir)
	return exitOK
}

func printView(server *boardhttp.Server, stdout io.Writer) error {
	board := server.Board()
	if !slices.ContainsFunc(board.Loops, func(l boardview.Loop) bool { return l.View != nil }) {
		return errors.New("画面のデータを出せない")
	}
	raw, err := json.MarshalIndent(board, "", " ")
	say(stdout, string(raw))
	return err
}

func serve(server *boardhttp.Server, configs []string, port int, stdout io.Writer) error {
	for i, config := range configs {
		if _, err := settings.Read(config); err != nil {
			return fmt.Errorf("%d つ目のループ: %w", i+1, err)
		}
	}
	self, err := os.Executable()
	if err != nil {
		return fmt.Errorf("自分の実行ファイルの場所を引けない: %w", err)
	}
	server.Run = command.Own{Path: self, Log: server.Log}.Run
	if server.Screen, err = screen(server.Log); err != nil {
		return err
	}
	ln, err := boardhttp.Listen(port)
	if errors.Is(err, syscall.EADDRINUSE) {
		return fmt.Errorf("番号 %d は使われています。--port で変えてください", port)
	}
	if err != nil {
		return fmt.Errorf("待ち受けられない: %w", err)
	}
	// WHY: 組み立ての前に合図を受けると、Ctrl-C を押しても組み立てが終わるまで止まらない
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	say(stdout, "http://"+ln.Addr().String()+"/")
	return server.Serve(ctx, ln)
}

// WHY: 元の既定は loopctl を組むスクリプトと同じ所にする。違うと、画面と loopctl の版がずれる
func screen(log io.Writer) (string, error) {
	claude, err := userdir.Base("CLAUDE_CONFIG_DIR", ".claude")
	if err != nil {
		return "", err
	}
	root := filepath.Join(claude, "plugins", "marketplaces", guardsettings.Marketplace)
	if given := os.Getenv("LOOP_SKILLS_ROOT"); given != "" {
		root = given
	}
	cache, err := usercache.Dir("board")
	if err != nil {
		return "", err
	}
	return distbuild.Screen(filepath.Join(root, "skills", "improvement-loop", "board"), cache, func(from, to string) error {
		say(log, "画面を組み立てています（初めてのときは数分かかります）")
		return dockerBuild(from, to)
	})
}

func dockerBuild(from, to string) error {
	target, problem := dockertarget.Resolve(dockertarget.Exec)
	if problem != "" {
		return errors.New("Docker が使えないので、画面を組み立てられない: " + problem)
	}
	code, out := dockertarget.Within(buildLimit, []string{"docker", "--context", target.Context, "build", "--builder", target.Builder,
		"--output", "type=local,dest=" + to, from})
	if code != 0 {
		lines := strings.Split(strings.TrimSpace(out), "\n")
		return errors.New("画面を組み立てられない:\n" + strings.Join(lines[max(0, len(lines)-shownLines):], "\n"))
	}
	return nil
}

func say(w io.Writer, text string) {
	_, _ = fmt.Fprintln(w, text) // WHY: 書けないときは知らせる先が無く、終了コードで伝える
}

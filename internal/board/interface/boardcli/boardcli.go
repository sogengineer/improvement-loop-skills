//declscope:core

package boardcli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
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
	"github.com/sogengineer/improvement-loop-skills/internal/board/infrastructure/makework"
	"github.com/sogengineer/improvement-loop-skills/internal/board/infrastructure/source"
	"github.com/sogengineer/improvement-loop-skills/internal/board/interface/boardhttp"
	"github.com/sogengineer/improvement-loop-skills/internal/devtools/tlacheck/dockertarget"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/guardsettings"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/clock"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/settings"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/infrastructure/locale"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/interface/terminal"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/usercache"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/userdir"
)

const (
	exitOK    = 0
	exitError = 1
	exitUsage = 2

	defaultPort = makework.BoardPort
	buildLimit  = 15 * time.Minute
	shownLines  = 20
)

func Main(args []string, _ io.Reader, stdout, stderr io.Writer) int {
	language := locale.Detect()
	term := terminal.New(stdout, stderr, language)
	f := flag.NewFlagSet("board", flag.ContinueOnError)
	f.SetOutput(stderr)
	finder := &source.Finder{Log: stderr, Language: language}
	absolute := func(into *[]string) func(string) error {
		return func(v string) error {
			path, err := filepath.Abs(v)
			*into = append(*into, path)
			return err
		}
	}
	f.Func("config", message.New("config.yaml の場所（何回でも指定できる）", "Path to config.yaml (repeatable)").In(language), absolute(&finder.Configs))
	f.Func("loops", message.New("ループのフォルダの親（何回でも指定できる。中の */config.yaml を読むたびに並べ直す）",
		"Parent of loop folders (repeatable; the */config.yaml inside are listed again on each read)").In(language), absolute(&finder.Dirs))
	port := f.Int("port", defaultPort, message.New("待ち受ける番号（0 は空いている番号）", "Port to listen on (0 picks a free one)").In(language))
	printOnce := f.Bool("print", false, message.New("画面のデータを1回出して終わる", "Print the screen data once and exit").In(language))
	var tailnet []string
	f.Func("tailscale-name", message.New("この .ts.net の名前の https の画面からも受ける（1つだけ。例: mac.example.ts.net）",
		"Also accept the https screen at this .ts.net name (only one, e.g. mac.example.ts.net)").In(language), func(v string) error {
		tailnet = append(tailnet, v)
		return nil
	})
	screenOnly := f.Bool("screen", false, message.New("画面を組み立てて、フォルダの場所を1行出して終わる（ほかの指定はできない）",
		"Build the screen, print its folder on one line, and exit (takes no other options)").In(language))
	usage := func() int {
		term.Warn(message.New("使い方: loopctl board [--config <config.yaml> …] [--loops <フォルダ> …] [--port 8777｜--print｜--screen]",
			"Usage: loopctl board [--config <config.yaml> …] [--loops <folder> …] [--port 8777 | --print | --screen]"))
		term.Warn(message.New("どちらも無いときは、利用者の設定のファイル（~/.config/improvement-loop/board.json）の loops を使う",
			"With neither, loops in the user settings file (~/.config/improvement-loop/board.json) are used"))
		return exitUsage
	}
	if f.Parse(args) != nil {
		return usage()
	}
	// WHY: 空白で並べた2つ目の名前は位置引数になるので、数に入れないと例の無い断り方になる
	if len(tailnet) > 0 {
		tailnet = append(tailnet, f.Args()...)
	}
	names, err := tailnetNames(tailnet, *printOnce || *screenOnly)
	if err != nil {
		term.Fail(err)
		return exitUsage
	}
	if f.NArg() > 0 || *screenOnly && f.NFlag() > 1 {
		return usage()
	}
	if *screenOnly {
		return printScreen(stdout, term)
	}
	if err := finder.Check(); errors.Is(err, source.ErrNoLoops) {
		return usage()
	} else if err != nil {
		term.Fail(err)
		return exitError
	}
	server := &boardhttp.Server{Loops: finder.List, GitHub: &source.GitHub{}, Now: clock.Now, Log: stderr, Language: language}
	show := func() error { return serve(server, finder.Configs, *port, names, stdout, term) }
	if *printOnce {
		show = func() error { return printView(server, stdout) }
	}
	if err := show(); err != nil {
		term.Fail(err)
		return exitError
	}
	return exitOK
}

// WHY: 組み立てや待ち受けの前に断らないと、指定が効かないまま起きたように見える
func tailnetNames(given []string, idle bool) ([]boardhttp.TailnetName, error) {
	switch {
	case len(given) == 0:
		return nil, nil
	case len(given) > 1:
		return nil, message.Errorf("--tailscale-name は1つだけ指定する（例: --tailscale-name mac.example.ts.net）",
			"Give --tailscale-name only once (e.g. --tailscale-name mac.example.ts.net)")
	case idle:
		return nil, message.Errorf("--tailscale-name は --print・--screen と一緒に指定できない（例: loopctl board --tailscale-name mac.example.ts.net）",
			"--tailscale-name cannot be combined with --print or --screen (e.g. loopctl board --tailscale-name mac.example.ts.net)")
	}
	name, err := boardhttp.NewTailnetName(given[0])
	if err != nil {
		return nil, err
	}
	return []boardhttp.TailnetName{name}, nil
}

// WHY: アプリを入れる手順が出力をそのまま場所として読むので、知らせは標準エラーへ出す
func printScreen(stdout io.Writer, term terminal.Terminal) int {
	dir, err := screen(term)
	if err != nil {
		term.Fail(err)
		return exitError
	}
	say(stdout, dir)
	return exitOK
}

func printView(server *boardhttp.Server, stdout io.Writer) error {
	board := server.Board()
	if !slices.ContainsFunc(board.Loops, func(l boardview.Loop) bool { return l.View != nil }) {
		return message.Errorf("画面のデータを出せない", "Cannot print the screen data")
	}
	raw, err := json.MarshalIndent(board, "", " ")
	say(stdout, string(raw))
	return err
}

func serve(server *boardhttp.Server, configs []string, port int, names []boardhttp.TailnetName, stdout io.Writer, term terminal.Terminal) error {
	for i, config := range configs {
		if _, err := settings.Read(config); err != nil {
			return message.Errorf("%d つ目のループ: %w", "Loop %d: %w", i+1, err)
		}
	}
	self, err := os.Executable()
	if err != nil {
		return message.Errorf("自分の実行ファイルの場所を引けない: %w", "Cannot locate this executable: %w", err)
	}
	server.Run = command.Own{Path: self, Log: server.Log, Language: server.Language}.Run
	server.Studio = func() (*makework.Studio, error) { return makework.NewStudio(self) }
	if server.Screen, err = screen(term); err != nil {
		return err
	}
	ln, err := boardhttp.Listen(port)
	if errors.Is(err, syscall.EADDRINUSE) {
		return message.Errorf("番号 %d は使われています。--port で変えてください", "Port %d is in use. Change it with --port", port)
	}
	if err != nil {
		return message.Errorf("待ち受けられない: %w", "Cannot listen: %w", err)
	}
	if err := unexposed(server.Studio, ln); err != nil {
		return errors.Join(err, ln.Close())
	}
	// WHY: 組み立ての前に合図を受けると、Ctrl-C を押しても組み立てが終わるまで止まらない
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	say(stdout, "http://"+ln.Addr().String()+"/")
	for _, name := range names {
		say(stdout, name.URL()+" "+message.New("この名前につながる端末からは、ループへの指示も書けます。",
			"Devices that can reach this name can also send instructions to your loops.").In(server.Language))
	}
	return server.Serve(ctx, ln, names...)
}

// WHY: 作業中の守りは始めた時の番号しか断てないので、ほかの番号で開くとエージェントから叩ける
func unexposed(studios func() (*makework.Studio, error), ln net.Listener) error {
	at, ok := ln.Addr().(*net.TCPAddr)
	studio, err := studios()
	if err != nil || !ok {
		return err
	}
	if studio.Exposed(at.Port) {
		return message.Errorf("解説動画を作っている間は、番号 %d で開けない。--port %d で開くか、作り終えてから開く",
			"Cannot open on port %d while a video is being made: use --port %d, or wait until it finishes", at.Port, defaultPort)
	}
	return nil
}

// WHY: 元の既定は loopctl を組むスクリプトと同じ所にする。違うと、画面と loopctl の版がずれる
func screen(term terminal.Terminal) (string, error) {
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
		term.Warn(message.New("画面を組み立てています（初めてのときは数分かかります）", "Building the screen (the first time takes a few minutes)"))
		return dockerBuild(from, to)
	})
}

func dockerBuild(from, to string) error {
	target, problem := dockertarget.Resolve(dockertarget.Exec)
	if problem != "" {
		return message.Errorf("Docker が使えないので、画面を組み立てられない: %s", "Cannot build the screen because Docker is unavailable: %s", problem)
	}
	code, out := dockertarget.Within(buildLimit, []string{"docker", "--context", target.Context, "build", "--builder", target.Builder,
		"--output", "type=local,dest=" + to, from})
	if code != 0 {
		lines := strings.Split(strings.TrimSpace(out), "\n")
		return message.Errorf("画面を組み立てられない:\n%s", "Cannot build the screen:\n%s", strings.Join(lines[max(0, len(lines)-shownLines):], "\n"))
	}
	return nil
}

func say(w io.Writer, text string) {
	_, _ = fmt.Fprintln(w, text) // WHY: 書けないときは知らせる先が無く、終了コードで伝える
}

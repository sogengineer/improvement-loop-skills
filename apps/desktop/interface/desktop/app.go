//declscope:core

package desktop

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/services/dock"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"
	"golang.org/x/sync/errgroup"

	"github.com/sogengineer/improvement-loop-skills/apps/desktop/application/menubar"
	"github.com/sogengineer/improvement-loop-skills/apps/desktop/application/wording"
	"github.com/sogengineer/improvement-loop-skills/internal/board/infrastructure/source"
	"github.com/sogengineer/improvement-loop-skills/internal/board/interface/boardhttp"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

const (
	appID      = "io.github.sogengineer.loop-board"
	background = 3
)

var dataPaths = []string{"/board.json", "/theme.json", "/pulls.json", "/pull.json", "/video.json", "/make.json", "/make.mp4", "/make.wav"}

type Config struct {
	Server      *boardhttp.Server
	Finder      *source.Finder
	Environment func(context.Context) error
	Loopctl     func() error
	Log         io.Writer
	Hidden      bool
	Version     string
	Icon        []byte
	Language    message.Language
}

type shell struct {
	config    Config
	app       *application.App
	window    *application.WebviewWindow
	tray      *application.SystemTray
	trayItems *application.Menu
	notifier  *notifications.NotificationService
	dock      *dock.DockService
	ready     context.Context
	running   context.Context
	opened    atomic.Bool
	shown     atomic.Bool
	placed    bool
	mu        sync.Mutex
	state     menubar.State
}

func Run(c Config) error {
	ready, loaded := context.WithCancel(context.Background())
	defer loaded()
	started, start := context.WithCancel(context.Background())
	defer start()
	running, stop := context.WithCancel(context.Background())
	defer stop()
	s := &shell{config: c, notifier: notifications.New(), dock: dock.New(), ready: ready, running: running, state: menubar.Unread(c.Language)}
	c.Server.Open = func(url string) error { return s.app.Browser.OpenURL(url) }
	c.Server.PickVideo = s.chooseVideo
	handler, err := c.Server.Handler(access(c.Language))
	if err != nil {
		return err
	}
	s.app = application.New(application.Options{
		Name:        wording.AppName,
		Description: wording.Version(c.Version).In(c.Language),
		Logger:      slog.New(slog.NewTextHandler(c.Log, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Services:    []application.Service{application.NewService(s.notifier), application.NewService(s.dock)},
		Assets:      application.AssetOptions{Handler: gate(ready.Done(), handler)},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID:               appID,
			OnSecondInstanceLaunch: func(application.SecondInstanceData) { s.open("") },
		},
	})
	s.openWindow()
	login := s.setMenus()
	s.addTray()
	s.notifier.OnNotificationResponse(s.pressed)
	s.app.Event.OnApplicationEvent(events.Mac.ApplicationShouldHandleReopen, func(*application.ApplicationEvent) { s.open("") })
	s.app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		start()
		s.showLogin(login)
	})
	// WHY: Mac では Run が戻らずに終わる。ここで待たないと、環境を取っているシェルが残る
	s.app.OnShutdown(func() {
		stop()
		<-ready.Done()
		c.Server.CloseVideos()
	})
	var group errgroup.Group
	group.SetLimit(background)
	group.Go(func() error {
		// WHY: 終えるために止めたシェルの失敗まで書くと、起動してすぐ終えるたびに誤りが残る
		if err := c.Environment(running); err != nil && running.Err() == nil {
			s.say(err)
		}
		loaded()
		select {
		case <-started.Done():
			s.watch(running)
		case <-running.Done():
		}
		return nil
	})
	group.Go(func() error {
		c.Server.RunMerges(running)
		return nil
	})
	group.Go(func() error {
		c.Server.RunVideos(running)
		return nil
	})
	err = s.app.Run()
	stop()
	if waited := group.Wait(); err == nil {
		err = waited
	}
	return err
}

// WHY: 言語を渡さないと、初めて開く窓が OS の言語でなく日本語になる
func access(language message.Language) boardhttp.Access {
	return boardhttp.Access{Scheme: "wails", Hosts: []string{"localhost"}, Embedded: true, Language: language}
}

// WHY: 環境が取れる前に読むと、gh を見つけられず、別の設定のループを読む。画面のファイルは待たせない
func gate(ready <-chan struct{}, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost || slices.Contains(dataPaths, r.URL.Path) {
			select {
			case <-ready:
			case <-r.Context().Done():
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (s *shell) say(err error) {
	_, _ = fmt.Fprintln(s.config.Log, err) // WHY: 書けないときは知らせる先が無い
}
